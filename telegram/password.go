package telegram

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"

	"github.com/mtgo-labs/mtgo/internal/crypto"
	"github.com/mtgo-labs/mtgo/internal/securemem"
	"github.com/mtgo-labs/mtgo/tg"
)

// ErrPasswordAlreadyEnabled is returned when attempting to enable a cloud password
// but one is already set on the account.
var ErrPasswordAlreadyEnabled = errors.New("cloud password already enabled")

// ErrPasswordNotEnabled is returned when attempting to change or remove a cloud password
// but no cloud password is currently set on the account.
var ErrPasswordNotEnabled = errors.New("cloud password not enabled")

// computeNewPasswordHash derives the verifier for a NEW 2FA password. Per the
// MTProto SRP spec (https://core.telegram.org/api/srp), the client must append
// 32 sufficiently-random bytes to the server-provided salt1 before computing
// v = g^x mod p. It returns the verifier together with a copy of the algo whose
// Salt1 carries the appended bytes, which the caller MUST send as NewAlgo so the
// server can recompute the same hash.
func computeNewPasswordHash(algo *tg.PasswordKdfAlgoSha256sha256pbkdf2hmacsha512iter100000sha256modPow, password string) ([]byte, *tg.PasswordKdfAlgoSha256sha256pbkdf2hmacsha512iter100000sha256modPow, error) {
	extendedSalt1 := make([]byte, len(algo.Salt1)+32)
	copy(extendedSalt1, algo.Salt1)
	if _, err := rand.Read(extendedSalt1[len(algo.Salt1):]); err != nil {
		return nil, nil, fmt.Errorf("generate salt: %w", err)
	}

	newAlgo := *algo
	newAlgo.Salt1 = extendedSalt1

	// The hash is password-equivalent. Keep it in locked memory for the few
	// lines it is needed and wipe it after; the slice ComputePasswordHash
	// returns would otherwise linger until the garbage collector got to it.
	xHash := securemem.FromBytes(crypto.ComputePasswordHash(password, newAlgo.Salt1, newAlgo.Salt2))
	defer xHash.Destroy()
	x := new(big.Int).SetBytes(xHash.Bytes())
	p := new(big.Int).SetBytes(newAlgo.P)
	g := big.NewInt(int64(newAlgo.G))
	hash := new(big.Int).Exp(g, x, p).Bytes()
	if len(hash) < 256 {
		padded := make([]byte, 256)
		copy(padded[256-len(hash):], hash)
		hash = padded
	}
	if len(hash) > 256 {
		hash = hash[len(hash)-256:]
	}
	return hash, &newAlgo, nil
}

// EnableCloudPassword enables two-factor authentication by setting a cloud password
// on the account. password is the new password to set, and hint is an optional
// recovery hint. Returns ErrPasswordAlreadyEnabled if a password is already set,
// or an error if the client is not connected or the RPC call fails.
//
// Example:
//
//	ctx := context.Background()
//	err := client.EnableCloudPassword(ctx, "my-s3cret-p4ss", "favorite color")
//	if err != nil {
//	    log.Fatal(err)
//	}
func (c *PasswordMethods) EnableCloudPassword(ctx context.Context, password, hint string) error {
	if err := c.ensureConnectedContext(ctx); err != nil {
		return err
	}

	c.Log.Debug("enabling cloud password")
	rpc := c.Raw()
	pwd, err := rpc.AccountGetPassword(ctx)
	if err != nil {
		return fmt.Errorf("get password: %w", err)
	}

	if pwd.HasPassword {
		c.Log.Warn("password: cloud password already enabled")
		return ErrPasswordAlreadyEnabled
	}

	algo, ok := pwd.NewAlgo.(*tg.PasswordKdfAlgoSha256sha256pbkdf2hmacsha512iter100000sha256modPow)
	if !ok {
		return fmt.Errorf("unsupported password KDF algorithm: %T", pwd.NewAlgo)
	}

	newHash, newAlgo, err := computeNewPasswordHash(algo, password)
	if err != nil {
		return fmt.Errorf("compute new password hash: %w", err)
	}

	_, err = rpc.AccountUpdatePasswordSettings(ctx, &tg.AccountUpdatePasswordSettingsRequest{
		Password: &tg.InputCheckPasswordEmpty{},
		NewSettings: &tg.AccountPasswordInputSettings{
			NewAlgo:         newAlgo,
			NewPasswordHash: newHash,
			Hint:            hint,
		},
	})
	if err != nil {
		return err
	}
	c.Log.Info("password: cloud password enabled")
	return err
}

// ChangeCloudPassword changes the existing cloud password to newPassword with the
// given newHint. currentPassword must match the currently set password.
// Returns ErrPasswordNotEnabled if no cloud password is set, or an error if the
// client is not connected, the current password is incorrect, or the RPC call fails.
//
// Example:
//
//	ctx := context.Background()
//	err := client.ChangeCloudPassword(ctx, "old-password", "new-password", "new hint")
//	if err != nil {
//	    log.Fatal(err)
//	}
func (c *PasswordMethods) ChangeCloudPassword(ctx context.Context, currentPassword, newPassword, newHint string) error {
	if err := c.ensureConnectedContext(ctx); err != nil {
		return err
	}

	c.Log.Debug("changing cloud password")
	rpc := c.Raw()
	pwd, err := rpc.AccountGetPassword(ctx)
	if err != nil {
		return fmt.Errorf("get password: %w", err)
	}

	if !pwd.HasPassword {
		return ErrPasswordNotEnabled
	}

	srpInput, err := c.computeSRP(ctx, currentPassword)
	if err != nil {
		return fmt.Errorf("compute SRP: %w", err)
	}

	algo, ok := pwd.NewAlgo.(*tg.PasswordKdfAlgoSha256sha256pbkdf2hmacsha512iter100000sha256modPow)
	if !ok {
		return fmt.Errorf("unsupported password KDF algorithm: %T", pwd.NewAlgo)
	}

	newHash, newAlgo, err := computeNewPasswordHash(algo, newPassword)
	if err != nil {
		return fmt.Errorf("compute new password hash: %w", err)
	}

	_, err = rpc.AccountUpdatePasswordSettings(ctx, &tg.AccountUpdatePasswordSettingsRequest{
		Password: srpInput,
		NewSettings: &tg.AccountPasswordInputSettings{
			NewAlgo:         newAlgo,
			NewPasswordHash: newHash,
			Hint:            newHint,
		},
	})
	if err != nil {
		return err
	}
	c.Log.Info("password: cloud password changed")
	return err
}

// RemoveCloudPassword disables two-factor authentication by removing the cloud password
// from the account. password must match the currently set password.
// Returns ErrPasswordNotEnabled if no cloud password is set, or an error if the
// client is not connected, the password is incorrect, or the RPC call fails.
//
// Example:
//
//	ctx := context.Background()
//	err := client.RemoveCloudPassword(ctx, "my-current-password")
//	if err != nil {
//	    log.Fatal(err)
//	}
func (c *PasswordMethods) RemoveCloudPassword(ctx context.Context, password string) error {
	if err := c.ensureConnectedContext(ctx); err != nil {
		return err
	}

	c.Log.Debug("removing cloud password")
	rpc := c.Raw()
	pwd, err := rpc.AccountGetPassword(ctx)
	if err != nil {
		return fmt.Errorf("get password: %w", err)
	}

	if !pwd.HasPassword {
		return ErrPasswordNotEnabled
	}

	srpInput, err := c.computeSRP(ctx, password)
	if err != nil {
		return fmt.Errorf("compute SRP: %w", err)
	}

	_, err = rpc.AccountUpdatePasswordSettings(ctx, &tg.AccountUpdatePasswordSettingsRequest{
		Password:    srpInput,
		NewSettings: &tg.AccountPasswordInputSettings{},
	})
	if err != nil {
		return err
	}
	c.Log.Info("password: cloud password removed")
	return err
}

// ResetCloudPasswordResult reports the outcome of a cloud-password reset
// request started with ResetCloudPassword.
type ResetCloudPasswordResult struct {
	// OK is true when the password was reset immediately.
	OK bool
	// RetryDate is the unix time after which a new request may be attempted
	// (set when too many reset requests were made recently).
	RetryDate int32
	// UntilDate is the unix time when the pending reset takes effect.
	UntilDate int32
}

// ResetCloudPassword starts resetting the cloud password when the current one
// is forgotten. The server schedules the reset and confirms it after a
// safety wait; until then the old password (and login) keeps working.
func (c *PasswordMethods) ResetCloudPassword(ctx context.Context) (*ResetCloudPasswordResult, error) {
	if err := c.ensureConnectedContext(ctx); err != nil {
		return nil, err
	}

	c.Log.Debug("resetting cloud password")
	result, err := c.Raw().AccountResetPassword(ctx)
	if err != nil {
		return nil, fmt.Errorf("reset cloud password: %w", err)
	}
	switch v := result.(type) {
	case *tg.AccountResetPasswordOk:
		return &ResetCloudPasswordResult{OK: true}, nil
	case *tg.AccountResetPasswordRequestedWait:
		return &ResetCloudPasswordResult{UntilDate: v.UntilDate}, nil
	case *tg.AccountResetPasswordFailedWait:
		return &ResetCloudPasswordResult{RetryDate: v.RetryDate}, nil
	default:
		return nil, fmt.Errorf("reset cloud password: unexpected result %T", result)
	}
}
