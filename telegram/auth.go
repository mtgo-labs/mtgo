package telegram

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/mtgo-labs/mtgo/internal/crypto"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
	"github.com/mtgo-labs/mtgo/tgerr"
)

type signOutContextKey struct{}

var errExplicitSignOut = errors.New("telegram: explicit sign out")

// RecaptchaSolver obtains a token for a Telegram RECAPTCHA_CHECK challenge.
// Implementations may use a native SDK, browser, or external solving service.
type RecaptchaSolver interface {
	SolveRecaptcha(ctx context.Context, packageID, action, key string) (string, error)
}

// SendCodeResult holds the outcome of an auth code request sent to a phone number.
// Use the PhoneCodeHash when calling SignIn or SignUp to correlate the code with
// the original request. Inspect NextType and Timeout to determine whether the user
// can request a different delivery method and how long to wait before resending.
//
// Example:
//
//	result, err := client.SendPhoneNumberCode(ctx, "+1234567890")
//	if err != nil {
//	    log.Fatal(err)
//	}
//	fmt.Println("code hash:", result.PhoneCodeHash)
//	fmt.Println("timeout:", result.Timeout)
type SendCodeResult struct {
	// PhoneCodeHash is the server-generated identifier for this code request.
	// It must be passed verbatim to SignIn or SignUp; without it the server
	// cannot validate the code.
	PhoneCodeHash string
	// Type describes the delivery method used for the current code (e.g. SMS,
	// call, flash call, fragment). Use this to inform the user how the code was sent.
	Type tg.SentCodeTypeClass
	// NextType indicates an alternative code delivery method the user may request
	// via another SendPhoneNumberCode call. It is nil when no alternative method is available.
	NextType tg.CodeTypeClass
	// Timeout is the number of seconds the user should wait before requesting
	// a new code. A value of 0 means no timeout was specified by the server.
	Timeout int
}

// SendPhoneNumberCode requests Telegram to send a verification code to the given phone number.
// This is the first step in the authentication flow and must be called before SignIn
// or SignUp.
//
// Returns a SendCodeResult containing the phone code hash needed for subsequent calls.
// Returns an error if the request fails due to invalid phone number, rate limiting
// (FloodWait), or network issues. Returns an error wrapping "already authenticated"
// if the session is already authorized.
//
// Example:
//
//	ctx := context.Background()
//	result, err := client.SendPhoneNumberCode(ctx, "+1234567890")
//	if err != nil {
//	    log.Fatal(err)
//	}
//	fmt.Println("phone code hash:", result.PhoneCodeHash)
func (c *AuthMethods) SendPhoneNumberCode(ctx context.Context, phoneNumber string) (*SendCodeResult, error) {
	if err := c.ensureConnectedContext(ctx); err != nil {
		return nil, err
	}
	c.Log.Debug("auth: SendPhoneNumberCode")
	rpc := c.Raw()
	cfg := c.config()
	req := &tg.AuthSendCodeRequest{
		PhoneNumber: phoneNumber,
		APIID:       cfg.APIID,
		APIHash:     cfg.APIHash,
		Settings:    &tg.CodeSettings{},
	}
	result, err := rpc.AuthSendCode(ctx, req)
	if err != nil {
		action, key, challenge := parseRecaptchaChallenge(err)
		solver := cfg.RecaptchaSolver
		if challenge && solver != nil {
			token, solveErr := solver.SolveRecaptcha(ctx, cfg.Device.PackageID, action, key)
			if solveErr != nil {
				return nil, fmt.Errorf("solve recaptcha: %w", solveErr)
			}
			token = strings.TrimSpace(token)
			if token == "" {
				return nil, fmt.Errorf("solve recaptcha: empty token")
			}

			wrapped, retryErr := rpc.InvokeWithReCaptcha(ctx, &tg.InvokeWithReCaptchaRequest{
				Token: token,
				Query: req,
			})
			if retryErr != nil {
				return nil, fmt.Errorf("send code with recaptcha: %w", retryErr)
			}
			var ok bool
			result, ok = wrapped.(tg.SentCodeClass)
			if !ok {
				return nil, fmt.Errorf("unexpected recaptcha send code result type %T", wrapped)
			}
		} else {
			return nil, err
		}
	}
	return parseSentCode(result)
}

// parseSentCode converts a raw sent-code result into a SendCodeResult.
func parseSentCode(result tg.SentCodeClass) (*SendCodeResult, error) {
	switch v := result.(type) {
	case *tg.AuthSentCode:
		scr := &SendCodeResult{
			PhoneCodeHash: v.PhoneCodeHash,
			Type:          v.Type,
		}
		if v.NextType != nil {
			scr.NextType = v.NextType
		}
		if v.Timeout != 0 {
			scr.Timeout = int(v.Timeout)
		}
		return scr, nil
	case *tg.AuthSentCodeSuccess:
		return nil, ErrAlreadyAuthed
	default:
		return nil, fmt.Errorf("unexpected send code result type %T", result)
	}
}

// ResendPhoneNumberCode re-requests the verification code for an ongoing
// sign-in, typically to deliver it through the next code type (for example
// from SMS to a phone call). reason is an optional free-form description for
// server-side abuse tracking and may be empty.
func (c *AuthMethods) ResendPhoneNumberCode(ctx context.Context, phoneNumber, phoneCodeHash, reason string) (*SendCodeResult, error) {
	if err := c.ensureConnectedContext(ctx); err != nil {
		return nil, err
	}
	c.Log.Debug("auth: ResendPhoneNumberCode")
	result, err := c.Raw().AuthResendCode(ctx, &tg.AuthResendCodeRequest{
		PhoneNumber:   phoneNumber,
		PhoneCodeHash: phoneCodeHash,
		Reason:        reason,
	})
	if err != nil {
		return nil, fmt.Errorf("resend phone number code: %w", err)
	}
	return parseSentCode(result)
}

// SendChangePhoneNumberCode starts a phone-number change by requesting a
// verification code for the new number. Complete the change with
// ChangePhoneNumber using the returned phone code hash.
func (c *AuthMethods) SendChangePhoneNumberCode(ctx context.Context, phoneNumber string) (*SendCodeResult, error) {
	if err := c.ensureConnectedContext(ctx); err != nil {
		return nil, err
	}
	c.Log.Debug("auth: SendChangePhoneNumberCode")
	result, err := c.Raw().AccountSendChangePhoneCode(ctx, &tg.AccountSendChangePhoneCodeRequest{
		PhoneNumber: phoneNumber,
		Settings:    &tg.CodeSettings{},
	})
	if err != nil {
		return nil, fmt.Errorf("send change phone number code: %w", err)
	}
	return parseSentCode(result)
}

// ChangePhoneNumber completes a phone-number change with the code delivered
// to the new number and returns the updated user. The new number becomes the
// sign-in number for the account.
func (c *AuthMethods) ChangePhoneNumber(ctx context.Context, phoneNumber, phoneCodeHash, phoneCode string) (*types.User, error) {
	if err := c.ensureConnectedContext(ctx); err != nil {
		return nil, err
	}
	c.Log.Debug("auth: ChangePhoneNumber")
	result, err := c.Raw().AccountChangePhone(ctx, &tg.AccountChangePhoneRequest{
		PhoneNumber:   phoneNumber,
		PhoneCodeHash: phoneCodeHash,
		PhoneCode:     phoneCode,
	})
	if err != nil {
		return nil, fmt.Errorf("change phone number: %w", err)
	}
	return types.ParseUser(result), nil
}

func parseRecaptchaChallenge(err error) (action, key string, ok bool) {
	message := err.Error()
	if rpcErr, matched := tgerr.As(err); matched {
		message = rpcErr.Message
	}

	const prefix = "RECAPTCHA_CHECK_"
	start := strings.Index(message, prefix)
	if start < 0 {
		return "", "", false
	}
	payload := message[start+len(prefix):]
	action, key, ok = strings.Cut(payload, "__")
	if !ok || action == "" || key == "" {
		return "", "", false
	}
	return action, key, true
}

// SignIn authenticates a user with the phone number, verification code, and the
// phone code hash returned by SendPhoneNumberCode. Call this after the user receives and enters
// the code delivered to their device.
//
// Returns the authenticated User on success.
// Returns an error wrapping "2FA is enabled: use CheckPassword instead" when the
// account has two-factor authentication enabled and CheckPassword must be called
// with the account password.
// Returns an error wrapping "sign up required: use SignUp method" when the phone
// number is not yet registered on Telegram and SignUp must be called instead.
//
// Example:
//
//	user, err := client.SignIn(ctx, "+1234567890", result.PhoneCodeHash, "12345")
//	if err != nil {
//	    log.Fatal(err)
//	}
//	fmt.Println("signed in as:", user.FirstName)
func (c *AuthMethods) SignIn(ctx context.Context, phoneNumber, phoneCodeHash, phoneCode string) (*types.User, error) {
	if err := c.ensureConnectedContext(ctx); err != nil {
		return nil, err
	}
	ctx, authAttempt := c.withAuthAttempt(ctx)
	c.Log.Debug("auth: SignIn")
	rpc := c.Raw()
	result, err := rpc.AuthSignIn(ctx, &tg.AuthSignInRequest{
		PhoneNumber:   phoneNumber,
		PhoneCodeHash: phoneCodeHash,
		PhoneCode:     phoneCode,
	})
	if err != nil {
		if tgerr.Is(err, tgerr.ErrSessionPasswordNeeded) {
			c.Log.Debug("auth: 2FA required")
			return nil, Err2FARequired
		}
		return nil, err
	}
	switch v := result.(type) {
	case *tg.AuthAuthorization:
		user := types.ParseUser(v.User)
		if err := c.commitAuthorizedUser(user, authAttempt.generation.Load()); err != nil {
			return nil, err
		}
		c.Log.Info("auth: SignIn successful")
		return user, nil
	case *tg.AuthAuthorizationSignUpRequired:
		return nil, ErrSignUpRequired
	default:
		return nil, fmt.Errorf("unexpected sign in result type %T", result)
	}
}

// SignUp registers a new Telegram account for a phone number that is not yet
// associated with any account. This must be called only after SignIn returns a
// "sign up required" error, reusing the same phoneCodeHash from the original
// SendPhoneNumberCode call.
//
// lastName is optional; only the first element is used if provided.
//
// Returns the newly created User on success.
// Returns an error if the phone code hash is invalid, the code has expired,
// or the sign-up is otherwise rejected by the server.
//
// Example:
//
//	user, err := client.SignUp(ctx, "+1234567890", result.PhoneCodeHash, "John", "Doe")
//	if err != nil {
//	    log.Fatal(err)
//	}
//	fmt.Println("registered as:", user.FirstName, user.LastName)
func (c *AuthMethods) SignUp(ctx context.Context, phoneNumber, phoneCodeHash, firstName string, lastName ...string) (*types.User, error) {
	if err := c.ensureConnectedContext(ctx); err != nil {
		return nil, err
	}
	ctx, authAttempt := c.withAuthAttempt(ctx)
	c.Log.Debug("auth: SignUp")
	ln := ""
	if len(lastName) > 0 {
		ln = lastName[0]
	}
	rpc := c.Raw()
	result, err := rpc.AuthSignUp(ctx, &tg.AuthSignUpRequest{
		PhoneNumber:   phoneNumber,
		PhoneCodeHash: phoneCodeHash,
		FirstName:     firstName,
		LastName:      ln,
	})
	if err != nil {
		return nil, err
	}
	switch v := result.(type) {
	case *tg.AuthAuthorization:
		user := types.ParseUser(v.User)
		if err := c.commitAuthorizedUser(user, authAttempt.generation.Load()); err != nil {
			return nil, err
		}
		c.Log.Info("auth: SignUp successful")
		return user, nil
	default:
		return nil, fmt.Errorf("unexpected sign up result type %T", result)
	}
}

// SignOut logs the current session out of Telegram and disconnects the client
// from the server. After a successful sign-out the session is invalidated and
// cannot be reused; a new authentication flow is required to reconnect.
//
// Returns (true, nil) on success.
// Returns (false, err) if the server rejects the log-out request or a network
// error occurs. Note that Disconnect errors are silently ignored since the
// session is already invalidated server-side.
//
// Example:
//
//	ok, err := client.SignOut(ctx)
//	if err != nil {
//	    log.Printf("sign out failed: %v", err)
//	    return
//	}
//	fmt.Println("signed out:", ok)
func (c *AuthMethods) SignOut(ctx context.Context) (bool, error) {
	if err := c.ensureConnectedContext(ctx); err != nil {
		return false, err
	}

	// Own the connection lifecycle before sending auth.logOut. A session-exit
	// watcher may schedule reconnect as the server revokes the key, but it cannot
	// publish or dial a replacement while this transition owns autoConnectMu.
	c.autoConnectMu.Lock()
	if err := c.authLossError(); err != nil {
		c.autoConnectMu.Unlock()
		return false, err
	}
	if err := c.state.requireConnected(); err != nil {
		c.autoConnectMu.Unlock()
		return false, err
	}
	c.explicitLogout.Store(true)

	c.Log.Info("auth: SignOut")
	rpc := c.Raw()
	logoutCtx := context.WithValue(ctx, signOutContextKey{}, true)
	_, err := rpc.AuthLogOut(logoutCtx)
	if err != nil {
		if c.authLossError() == nil {
			c.explicitLogout.Store(false)
		}
		c.autoConnectMu.Unlock()
		return false, err
	}

	// Drain auth classifiers and successful auth commits, then stop every
	// session before closing storage. Reuse the durable terminal-auth transition
	// so key/identity cleanup and Sync failures remain latched and fail closed.
	c.authDecisionMu.Lock()
	loss, _ := c.latchMainAuthLoss(errExplicitSignOut)
	c.finishMainAuthInvalidation(loss)
	c.cleanupSessionsLocked(false)
	c.resetTakeout()
	result := c.authLossResult(loss)
	c.closeStorageLocked()
	c.authDecisionMu.Unlock()
	c.autoConnectMu.Unlock()

	if c.reconnectMgr != nil {
		c.reconnectMgr.Stop()
	}
	c.stopPlugins(context.Background())
	c.signalReconnect()
	c.connMetrics.recordDisconnected(result.Cleanup)
	if result.Cleanup != nil {
		return false, fmt.Errorf("sign out credential cleanup: %w", result.Cleanup)
	}
	c.Log.Info("auth: signed out successfully")
	return true, nil
}

// GetPasswordHint retrieves the optional hint string configured for the account's
// two-factor authentication password. Use this to help the user recall their
// password before calling CheckPassword.
//
// Returns an empty string when no hint has been set by the user.
// Returns an error if the server request fails or the session is not authorized.
func (c *AuthMethods) GetPasswordHint(ctx context.Context) (string, error) {
	if err := c.ensureConnectedContext(ctx); err != nil {
		return "", err
	}
	rpc := c.Raw()
	pwd, err := rpc.AccountGetPassword(ctx)
	if err != nil {
		return "", err
	}
	return pwd.Hint, nil
}

// CheckPassword completes authentication for an account that has two-factor
// authentication (2FA) enabled. Call this only after SignIn returns the
// "2FA is enabled" error.
//
// The password is verified server-side using the Secure Remote Password (SRP)
// protocol; the plaintext password is never sent over the wire.
//
// Returns the authenticated User on success.
// Returns an error if the password is incorrect, the SRP computation fails
// (e.g. unsupported KDF algorithm), or a network error occurs.
//
// Example:
//
//	user, err := client.CheckPassword(ctx, "my_secure_password")
//	if err != nil {
//	    log.Fatal(err)
//	}
//	fmt.Println("authenticated as:", user.FirstName)
func (c *AuthMethods) CheckPassword(ctx context.Context, password string) (*types.User, error) {
	// A Go string cannot be wiped; CheckPasswordBytes lets callers keep the
	// password out of one.
	return c.CheckPasswordBytes(ctx, []byte(password))
}

// CheckPasswordBytes authenticates the account's two-factor authentication
// password, held in bytes so it never has to become a Go string — pass
// LockedBuffer.Bytes(). password is used in place and left untouched for the
// caller to wipe.
//
// Returns the authorized user on success, or an error if the client is not
// connected, the password is wrong (PASSWORD_HASH_INVALID), or the RPC fails.
//
// Example:
//
//	buf := telegram.LockedBufferFromBytes([]byte(password))
//	defer buf.Destroy()
//	user, err := client.CheckPasswordBytes(ctx, buf.Bytes())
//	if err != nil {
//	    log.Fatal(err)
//	}
//	fmt.Println("authenticated as:", user.FirstName)
func (c *AuthMethods) CheckPasswordBytes(ctx context.Context, password []byte) (*types.User, error) {
	if err := c.ensureConnectedContext(ctx); err != nil {
		return nil, err
	}
	ctx, authAttempt := c.withAuthAttempt(ctx)
	c.Log.Debug("auth: CheckPassword")
	srp, err := c.computeSRPBytes(ctx, password)
	if err != nil {
		return nil, fmt.Errorf("compute SRP: %w", err)
	}
	rpc := c.Raw()
	result, err := rpc.AuthCheckPassword(ctx, &tg.AuthCheckPasswordRequest{
		Password: srp,
	})
	if err != nil {
		return nil, err
	}
	switch v := result.(type) {
	case *tg.AuthAuthorization:
		user := types.ParseUser(v.User)
		if err := c.commitAuthorizedUser(user, authAttempt.generation.Load()); err != nil {
			return nil, err
		}
		c.Log.Info("auth: CheckPassword successful")
		return user, nil
	default:
		return nil, fmt.Errorf("unexpected check password result type %T", result)
	}
}

// RecoverPassword authenticates the user using a recovery code sent to the
// account's recovery email address. This is the fallback path when the user
// cannot remember their 2FA password.
//
// The recovery code must be obtained by first requesting it through the
// Telegram app's password recovery flow.
//
// Returns the authenticated User on success.
// Returns an error if the recovery code is invalid or expired, or if the
// server rejects the request.
func (c *AuthMethods) RecoverPassword(ctx context.Context, code string) (*types.User, error) {
	if err := c.ensureConnectedContext(ctx); err != nil {
		return nil, err
	}
	ctx, authAttempt := c.withAuthAttempt(ctx)
	c.Log.Debug("auth: RecoverPassword")
	rpc := c.Raw()
	result, err := rpc.AuthRecoverPassword(ctx, &tg.AuthRecoverPasswordRequest{
		Code: code,
	})
	if err != nil {
		return nil, err
	}
	switch v := result.(type) {
	case *tg.AuthAuthorization:
		user := types.ParseUser(v.User)
		if err := c.commitAuthorizedUser(user, authAttempt.generation.Load()); err != nil {
			return nil, err
		}
		c.Log.Info("auth: RecoverPassword successful")
		return user, nil
	default:
		return nil, fmt.Errorf("unexpected recover password result type %T", result)
	}
}

// RequestPasswordRecovery asks Telegram to email a recovery code for an
// account whose cloud password is unknown. It is the first half of the 2FA
// recovery flow: the code it triggers is completed with RecoverPassword.
//
// Returns a masked email pattern (for example "sm***@gmail.com") describing
// where the code was sent.
//
// Example:
//
//	pattern, err := client.RequestPasswordRecovery(ctx)
//	if err != nil {
//	    log.Fatal(err)
//	}
//	fmt.Println("recovery code sent to:", pattern)
func (c *AuthMethods) RequestPasswordRecovery(ctx context.Context) (string, error) {
	if err := c.ensureConnectedContext(ctx); err != nil {
		return "", err
	}
	c.Log.Debug("auth: RequestPasswordRecovery")
	result, err := c.Raw().AuthRequestPasswordRecovery(ctx)
	if err != nil {
		return "", err
	}
	return result.EmailPattern, nil
}

// commitAuthorizedUser serializes successful authorization with terminal auth
// classification and cleanup. Holding authLossMu through persistence makes the
// ordering explicit: a latched loss rejects the write, otherwise later cleanup
// runs after this write and clears it.
func (c *Client) commitAuthorizedUser(user *types.User, authGeneration uint64) error {
	c.authDecisionMu.Lock()
	defer c.authDecisionMu.Unlock()

	c.authLossMu.Lock()
	defer c.authLossMu.Unlock()
	if c.authLoss != nil {
		return c.authLoss.result
	}
	if c.explicitLogout.Load() || c.authGeneration.Load() != authGeneration {
		return ErrNotConnected
	}
	if err := c.state.requireConnected(); err != nil {
		return err
	}
	c.SetMe(user)
	c.saveMeToStorage(user)
	return nil
}

func (c *Client) computeSRP(ctx context.Context, password string) (tg.InputCheckPasswordSRPClass, error) {
	// The conversion copies; crypto.ComputeSRP wipes the copy.
	return c.computeSRPBytes(ctx, []byte(password))
}

func (c *Client) computeSRPBytes(ctx context.Context, password []byte) (tg.InputCheckPasswordSRPClass, error) {
	rpc := c.Raw()
	pwd, err := rpc.AccountGetPassword(ctx)
	if err != nil {
		return nil, fmt.Errorf("get password: %w", err)
	}

	return computeCheckPasswordSRPBytes(pwd, password)
}

func computeCheckPasswordSRP(pwd *tg.AccountPassword, password string) (tg.InputCheckPasswordSRPClass, error) {
	return computeCheckPasswordSRPBytes(pwd, []byte(password))
}

func computeCheckPasswordSRPBytes(pwd *tg.AccountPassword, password []byte) (tg.InputCheckPasswordSRPClass, error) {
	algo, ok := pwd.CurrentAlgo.(*tg.PasswordKdfAlgoSha256sha256pbkdf2hmacsha512iter100000sha256modPow)
	if !ok {
		return nil, fmt.Errorf("unsupported password KDF algorithm: %T", pwd.CurrentAlgo)
	}

	g := big.NewInt(int64(algo.G))
	p := new(big.Int).SetBytes(algo.P)

	salt1 := algo.Salt1
	salt2 := algo.Salt2

	result, err := crypto.ComputeSRPBytes(salt1, salt2, g, p, pwd.SRPB, pwd.SRPID, password)
	if err != nil {
		return nil, fmt.Errorf("compute SRP: %w", err)
	}

	return &tg.InputCheckPasswordSRP{
		SRPID: result.SrpID,
		A:     result.A,
		M1:    result.M1,
	}, nil
}

// Session represents a single active Telegram session with device and network metadata.
// Each entry in ActiveSessions corresponds to a device or application that is currently
// logged into the account. Use the Hash field to identify and terminate sessions via ResetSession.
//
// Example:
//
//	sessions, _ := client.GetActiveSessions(ctx)
//	for _, s := range sessions.Sessions {
//	    fmt.Printf("%s on %s (IP: %s)\n", s.DeviceModel, s.Platform, s.IP)
//	}
type Session struct {
	Hash               int64
	DeviceModel        string
	Platform           string
	SystemVersion      string
	ApplicationName    string
	ApplicationVersion string
	DateCreated        int32
	DateActive         int32
	IP                 string
	Country            string
	Region             string
}

// ActiveSessions holds the list of all active sessions for the authorized account.
// The AuthorizationTTLDays field indicates how long inactive sessions remain valid
// before the server automatically terminates them.
//
// Example:
//
//	result, _ := client.GetActiveSessions(ctx)
//	fmt.Printf("TTL: %d days, active sessions: %d\n",
//	    result.AuthorizationTTLDays, len(result.Sessions))
type ActiveSessions struct {
	AuthorizationTTLDays int
	Sessions             []Session
}

// GetActiveSessions retrieves all active sessions for the currently authorized account.
// The returned list includes the current session along with all other devices that are
// logged in.
//
// Example:
//
//	sessions, err := client.GetActiveSessions(ctx)
//	if err != nil {
//	    log.Fatal(err)
//	}
//	for _, s := range sessions.Sessions {
//	    fmt.Printf("%s (%s) - IP: %s\n", s.DeviceModel, s.Platform, s.IP)
//	}
func (c *AuthMethods) GetActiveSessions(ctx context.Context) (*ActiveSessions, error) {
	if err := c.ensureConnectedContext(ctx); err != nil {
		return nil, err
	}
	c.Log.Debug("GetActiveSessions")
	rpc := c.Raw()
	result, err := rpc.AccountGetAuthorizations(ctx)
	if err != nil {
		return nil, err
	}

	sessions := make([]Session, 0, len(result.Authorizations))
	for _, auth := range result.Authorizations {
		a, ok := auth.(*tg.Authorization)
		if !ok {
			continue
		}
		sessions = append(sessions, Session{
			Hash:               a.Hash,
			DeviceModel:        a.DeviceModel,
			Platform:           a.Platform,
			SystemVersion:      a.SystemVersion,
			ApplicationName:    a.AppName,
			ApplicationVersion: a.AppVersion,
			DateCreated:        a.DateCreated,
			DateActive:         a.DateActive,
			IP:                 a.Ip,
			Country:            a.Country,
			Region:             a.Region,
		})
	}

	return &ActiveSessions{
		AuthorizationTTLDays: int(result.AuthorizationTTLDays),
		Sessions:             sessions,
	}, nil
}

// ResetSession terminates a specific session identified by its hash. Obtain the hash
// from the Session.Hash field returned by GetActiveSessions. The terminated session
// is immediately disconnected and its authorization is invalidated.
//
// Example:
//
//	sessions, _ := client.GetActiveSessions(ctx)
//	for _, s := range sessions.Sessions {
//	    if s.IP == "192.168.1.100" {
//	        client.ResetSession(ctx, s.Hash)
//	    }
//	}
func (c *AuthMethods) ResetSession(ctx context.Context, hash int64) error {
	if err := c.ensureConnectedContext(ctx); err != nil {
		return err
	}
	c.Log.Debugf("ResetSession hash=%d", hash)
	rpc := c.Raw()
	_, err := rpc.AccountResetAuthorization(ctx, &tg.AccountResetAuthorizationRequest{
		Hash: hash,
	})
	return err
}
