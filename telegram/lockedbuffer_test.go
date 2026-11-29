package telegram

import (
	"bytes"
	"context"
	"errors"
	"math/big"
	"sync/atomic"
	"testing"

	mtcrypto "github.com/mtgo-labs/mtgo/internal/crypto"
	"github.com/mtgo-labs/mtgo/tg"
	"github.com/mtgo-labs/mtgo/tgerr"
)

func TestLockedBufferFromBytesWipesSource(t *testing.T) {
	src := []byte("hunter2")
	buf := LockedBufferFromBytes(src)
	defer buf.Destroy()
	if string(buf.Bytes()) != "hunter2" {
		t.Fatalf("buffer holds %q", buf.Bytes())
	}
	if !bytes.Equal(src, make([]byte, len(src))) {
		t.Fatalf("source still holds %q", src)
	}

	fresh := NewLockedBuffer(16)
	defer fresh.Destroy()
	if fresh.Len() != 16 || !bytes.Equal(fresh.Bytes(), make([]byte, 16)) {
		t.Fatalf("NewLockedBuffer(16) = %d bytes, %q; want 16 zeroed bytes", fresh.Len(), fresh.Bytes())
	}
}

// srpAccountPassword is a server response the client can run SRP against.
func srpAccountPassword(srpID int64) *tg.AccountPassword {
	g := big.NewInt(3)
	b := new(big.Int).Exp(g, big.NewInt(12345), mtcrypto.GetDHPrime()).Bytes()
	srpB := make([]byte, 256)
	copy(srpB[256-len(b):], b)
	return &tg.AccountPassword{
		CurrentAlgo: &tg.PasswordKdfAlgoSha256sha256pbkdf2hmacsha512iter100000sha256modPow{
			Salt1: []byte("client-salt"),
			Salt2: []byte("server-salt"),
			G:     3,
			P:     mtcrypto.GetDHPrime().Bytes(),
		},
		SRPB:  srpB,
		SRPID: srpID,
	}
}

func sentSRPProof(t *testing.T, mock *mockBotRPCInvoke) *tg.InputCheckPasswordSRP {
	t.Helper()
	mock.mu.Lock()
	defer mock.mu.Unlock()
	for i := len(mock.calls) - 1; i >= 0; i-- {
		if req, ok := mock.calls[i].(*tg.AuthCheckPasswordRequest); ok {
			proof, ok := req.Password.(*tg.InputCheckPasswordSRP)
			if !ok {
				t.Fatalf("auth.checkPassword carried %T, want an SRP proof", req.Password)
			}
			return proof
		}
	}
	t.Fatal("no auth.checkPassword was sent")
	return nil
}

// The password goes from the caller's bytes to the SRP proof without being
// modified, and the proof is bound to the server's SRP session.
func TestCheckPasswordBytes(t *testing.T) {
	c, mock := newClientWithBotRPCMock(t)
	mock.setResult(tg.AccountGetPasswordTypeID, srpAccountPassword(77))
	mock.setResult(tg.AuthCheckPasswordTypeID, &tg.AuthAuthorization{User: &tg.User{ID: 42}})

	password := []byte("correct horse battery staple")
	user, err := c.CheckPasswordBytes(context.Background(), password)
	if err != nil {
		t.Fatalf("CheckPasswordBytes: %v", err)
	}
	if user == nil || user.ID != 42 {
		t.Fatalf("user = %+v, want id 42", user)
	}
	if string(password) != "correct horse battery staple" {
		t.Fatalf("password modified in place: %q", password)
	}
	proof := sentSRPProof(t, mock)
	if proof.SRPID != 77 || len(proof.A) != 256 || len(proof.M1) != 32 {
		t.Fatalf("proof = srp_id %d, %d-byte A, %d-byte M1; want 77, 256, 32", proof.SRPID, len(proof.A), len(proof.M1))
	}
}

// The string entry point is the bytes one underneath: same session, same
// shape of proof.
func TestCheckPasswordMatchesBytesPath(t *testing.T) {
	for _, call := range []struct {
		name string
		run  func(*Client) error
	}{
		{"string", func(c *Client) error { _, err := c.CheckPassword(context.Background(), "pw"); return err }},
		{"bytes", func(c *Client) error { _, err := c.CheckPasswordBytes(context.Background(), []byte("pw")); return err }},
	} {
		c, mock := newClientWithBotRPCMock(t)
		mock.setResult(tg.AccountGetPasswordTypeID, srpAccountPassword(9))
		mock.setResult(tg.AuthCheckPasswordTypeID, &tg.AuthAuthorization{User: &tg.User{ID: 1}})
		if err := call.run(c); err != nil {
			t.Fatalf("%s: %v", call.name, err)
		}
		if proof := sentSRPProof(t, mock); proof.SRPID != 9 {
			t.Fatalf("%s: proof srp_id = %d, want 9", call.name, proof.SRPID)
		}
	}
}

// The login flow consumes a LockedBuffer per attempt, destroys each one once
// used, retries a wrong password like the string path, and surfaces a
// provider error as a password-input error.
func TestLoginPasswordSecret(t *testing.T) {
	newClient := func(t *testing.T, checkResults ...any) (*Client, *mockBotRPCInvoke) {
		c, mock := newClientWithBotRPCMock(t)
		mock.setResult(tg.AccountGetPasswordTypeID, srpAccountPassword(5))
		seq := &sequentialMock{parent: mock, responses: map[uint32][]any{
			tg.AuthCheckPasswordTypeID: checkResults,
		}}
		c.testInvoker = seq
		return c, mock
	}
	invalid := &tgerr.Error{Code: 400, Type: "PASSWORD_HASH_INVALID"}

	t.Run("destroys every buffer", func(t *testing.T) {
		c, _ := newClient(t, invalid, invalid, invalid)
		var given []*LockedBuffer
		provider := func(context.Context, string) (*LockedBuffer, error) {
			buf := LockedBufferFromBytes([]byte("wrong"))
			given = append(given, buf)
			return buf, nil
		}
		if err := c.loginPasswordSecret(context.Background(), provider); err == nil {
			t.Fatal("a wrong password logged in")
		}
		if len(given) != maxAuthRetries {
			t.Fatalf("provider called %d times, want %d", len(given), maxAuthRetries)
		}
		for i, buf := range given {
			if buf.Bytes() != nil {
				t.Fatalf("buffer %d still holds the password after its attempt", i)
			}
		}
	})

	t.Run("authenticates on the right password", func(t *testing.T) {
		c, _ := newClient(t, invalid, &tg.AuthAuthorization{User: &tg.User{ID: 8}})
		var calls atomic.Int32
		provider := func(context.Context, string) (*LockedBuffer, error) {
			calls.Add(1)
			return LockedBufferFromBytes([]byte("right")), nil
		}
		if err := c.loginPasswordSecret(context.Background(), provider); err != nil {
			t.Fatalf("loginPasswordSecret: %v", err)
		}
		if calls.Load() != 2 {
			t.Fatalf("provider called %d times, want 2", calls.Load())
		}
	})

	t.Run("empty password aborts", func(t *testing.T) {
		c, _ := newClient(t)
		buf := NewLockedBuffer(0)
		err := c.loginPasswordSecret(context.Background(), func(context.Context, string) (*LockedBuffer, error) {
			return buf, nil
		})
		if err == nil || errors.Unwrap(err) == nil {
			t.Fatalf("empty password: %v, want a wrapped password-input error", err)
		}
	})

	t.Run("provider error aborts", func(t *testing.T) {
		c, _ := newClient(t)
		cancelled := errors.New("cancelled")
		err := c.loginPasswordSecret(context.Background(), func(context.Context, string) (*LockedBuffer, error) {
			return nil, cancelled
		})
		if !errors.Is(err, cancelled) {
			t.Fatalf("provider error surfaced as %v, want it wrapped", err)
		}
	})
}

func TestConfigPasswordSecretFuncMerge(t *testing.T) {
	provider := func(context.Context, string) (*LockedBuffer, error) { return nil, nil }
	c, err := NewClient(1, "hash", &Config{PasswordSecretFunc: provider})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if c.config().PasswordSecretFunc == nil {
		t.Fatal("PasswordSecretFunc was dropped by the config merge")
	}
}
