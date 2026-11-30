package telegram

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/mtgo-labs/mtgo/tgerr"
)

const maxAuthRetries = 3

// CodeFunc returns a one-time verification code for the given phone number.
// The phone parameter is the number the code was sent to.
// Return an empty string or error to abort the login.
type CodeFunc func(ctx context.Context, phone string) (string, error)

// PasswordFunc returns the two-factor authentication password.
// hint is the optional hint the user configured for their 2FA.
// Return an empty string or error to abort the login.
type PasswordFunc func(ctx context.Context, hint string) (string, error)

// PasswordSecretFunc returns the two-factor authentication password in
// locked memory, so it never has to become a Go string (which cannot be
// wiped). hint is the optional hint the user configured for their 2FA.
// Return an empty buffer or error to abort the login. The login flow
// destroys the buffer once it has used the password.
type PasswordSecretFunc func(ctx context.Context, hint string) (*LockedBuffer, error)

// TerminalCodeFunc reads a verification code from stdin.
func TerminalCodeFunc() CodeFunc {
	return func(_ context.Context, phone string) (string, error) {
		fmt.Printf("Enter the code sent to %s: ", phone)
		code, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil {
			return "", fmt.Errorf("read code: %w", err)
		}
		return strings.TrimSpace(code), nil
	}
}

// TerminalPasswordFunc reads a 2FA password from stdin (hidden input).
func TerminalPasswordFunc() PasswordFunc {
	return func(_ context.Context, hint string) (string, error) {
		if hint != "" {
			fmt.Printf("Enter 2FA password (hint: %s): ", hint)
		} else {
			fmt.Print("Enter 2FA password: ")
		}
		pw, err := readPassword()
		fmt.Println()
		if err != nil {
			return "", fmt.Errorf("read password: %w", err)
		}
		return strings.TrimSpace(string(pw)), nil
	}
}

// TerminalPasswordSecretFunc reads a 2FA password from stdin (hidden input)
// straight into locked memory. It trims surrounding whitespace like
// TerminalPasswordFunc and leaves nothing behind in the read buffer.
func TerminalPasswordSecretFunc() PasswordSecretFunc {
	return func(_ context.Context, hint string) (*LockedBuffer, error) {
		if hint != "" {
			fmt.Printf("Enter 2FA password (hint: %s): ", hint)
		} else {
			fmt.Print("Enter 2FA password: ")
		}
		pw, err := readPassword()
		fmt.Println()
		if err != nil {
			return nil, fmt.Errorf("read password: %w", err)
		}
		// LockedBufferFromBytes wipes pw; trimming moves what is left into a
		// buffer of its own so the discarded bytes are wiped too.
		buf := LockedBufferFromBytes(pw)
		trimmed := bytes.TrimSpace(buf.Bytes())
		if len(trimmed) == buf.Len() {
			return buf, nil
		}
		defer buf.Destroy()
		out := NewLockedBuffer(len(trimmed))
		copy(out.Bytes(), trimmed)
		return out, nil
	}
}

func readPassword() ([]byte, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return bufio.NewReader(os.Stdin).ReadBytes('\n')
	}

	pw, err := term.ReadPassword(fd)
	if err != nil {
		return bufio.NewReader(os.Stdin).ReadBytes('\n')
	}
	return pw, nil
}

// loginUser runs the interactive phone login flow:
//
//	//	SendPhoneNumberCode → code via CodeFunc → SignIn
//	  → if 2FA → password via PasswordFunc → CheckPassword
//	  → if sign-up required → SignUp
//
// It retries up to maxAuthRetries times on PHONE_CODE_INVALID or
// PASSWORD_HASH_INVALID errors. The flow is aborted on any other error.
func (c *Client) loginUser(ctx context.Context) error {
	phone := c.cfg.PhoneNumber
	if phone == "" {
		return fmt.Errorf("telegram: login: PhoneNumber is required")
	}

	codeFn := c.cfg.CodeFunc
	if codeFn == nil {
		codeFn = TerminalCodeFunc()
	}
	pwFn := c.cfg.PasswordFunc
	if pwFn == nil {
		pwFn = TerminalPasswordFunc()
	}

	fmt.Fprintf(os.Stderr, "login: sending code to %s...\n", phone)
	sentCode, err := c.SendPhoneNumberCode(ctx, phone)
	if err != nil {
		if errors.Is(err, ErrAlreadyAuthed) {
			return nil
		}
		return fmt.Errorf("send code: %w", err)
	}

	hash := sentCode.PhoneCodeHash

	for attempt := 0; attempt < maxAuthRetries; attempt++ {
		code, err := codeFn(ctx, phone)
		if err != nil {
			return fmt.Errorf("code input: %w", err)
		}

		_, err = c.SignIn(ctx, phone, hash, code)
		if err == nil {
			fmt.Fprintln(os.Stderr, "login: authenticated")
			return nil
		}

		if errors.Is(err, Err2FARequired) {
			if secretFn := c.cfg.PasswordSecretFunc; secretFn != nil {
				return c.loginPasswordSecret(ctx, secretFn)
			}
			return c.loginPassword(ctx, pwFn)
		}
		if errors.Is(err, ErrSignUpRequired) {
			return c.loginSignUp(ctx, phone, hash)
		}
		if tgerr.Is(err, "PHONE_CODE_INVALID") || tgerr.Is(err, "PHONE_CODE_EMPTY") {
			fmt.Fprintf(os.Stderr, "login: invalid code (%d/%d)\n", attempt+1, maxAuthRetries)
			continue
		}
		return fmt.Errorf("sign in: %w", err)
	}
	return fmt.Errorf("login: too many invalid code attempts")
}

func (c *Client) loginPassword(ctx context.Context, pwFn PasswordFunc) error {
	return c.loginPasswordFrom(ctx, func(ctx context.Context, hint string) ([]byte, func(), error) {
		pw, err := pwFn(ctx, hint)
		if err != nil {
			return nil, nil, err
		}
		// The string is the caller's to keep; only this copy is wiped.
		pwBytes := []byte(pw)
		return pwBytes, func() { clear(pwBytes) }, nil
	})
}

// loginPasswordSecret is loginPassword for a PasswordSecretFunc: the password
// goes from the caller's LockedBuffer to the SRP computation without ever
// being a Go string, and the buffer is destroyed once used.
func (c *Client) loginPasswordSecret(ctx context.Context, secretFn PasswordSecretFunc) error {
	return c.loginPasswordFrom(ctx, func(ctx context.Context, hint string) ([]byte, func(), error) {
		buf, err := secretFn(ctx, hint)
		if err != nil {
			return nil, nil, err
		}
		if buf == nil || buf.Len() == 0 {
			if buf != nil {
				buf.Destroy()
			}
			return nil, nil, errors.New("no password given")
		}
		c.warnIfUnlocked(buf)
		return buf.Bytes(), buf.Destroy, nil
	})
}

// loginPasswordFrom drives the 2FA step of the login flow. next yields the
// password for one attempt together with a release func that wipes it
// afterwards; the bytes are never turned into a Go string.
func (c *Client) loginPasswordFrom(ctx context.Context, next func(ctx context.Context, hint string) ([]byte, func(), error)) error {
	fmt.Fprintln(os.Stderr, "login: 2FA required")
	hint, _ := c.GetPasswordHint(ctx)

	for attempt := 0; attempt < maxAuthRetries; attempt++ {
		pw, release, err := next(ctx, hint)
		if err != nil {
			return fmt.Errorf("password input: %w", err)
		}

		_, err = c.CheckPasswordBytes(ctx, pw)
		release()
		if err == nil {
			fmt.Fprintln(os.Stderr, "login: 2FA authenticated")
			return nil
		}
		if tgerr.Is(err, "PASSWORD_HASH_INVALID") {
			c.Log.Warnf("login: invalid password (%d/%d)", attempt+1, maxAuthRetries)
			continue
		}
		return fmt.Errorf("check password: %w", err)
	}
	return fmt.Errorf("login: too many invalid password attempts")
}

func (c *Client) loginSignUp(ctx context.Context, phone, hash string) error {
	fmt.Print("Phone number not registered. Enter first name to sign up: ")
	firstName, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return fmt.Errorf("read first name: %w", err)
	}
	firstName = strings.TrimSpace(firstName)

	fmt.Print("Enter last name (optional): ")
	lastName, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	lastName = strings.TrimSpace(lastName)

	_, err = c.SignUp(ctx, phone, hash, firstName, lastName)
	if err != nil {
		return fmt.Errorf("sign up: %w", err)
	}
	c.Log.Info("login: signed up")
	return nil
}

// isAuthorized checks whether storage contains a user ID, indicating a prior
// successful authentication (auth.signIn or auth.importBotAuthorization).
// A bare auth key from DH exchange is NOT sufficient — the key is valid for
// encryption but has no associated user session until login completes.
func (c *Client) isAuthorized() bool {
	if c.storage == nil {
		return false
	}
	uid, err := c.storage.UserID()
	return err == nil && uid != 0
}
