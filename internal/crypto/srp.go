package crypto

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"fmt"
	"io"
	"math/big"
	"runtime"

	"golang.org/x/crypto/pbkdf2"
)

// secretSum is SHA-256 over the concatenated inputs. The digest is reset
// after summing so the absorbed bytes do not stay in its state.
func secretSum(data ...[]byte) []byte {
	h := sha256.New()
	for _, d := range data {
		h.Write(d)
	}
	out := h.Sum(nil)
	h.Reset()
	return out
}

// wipe zeroes every slice. Values derived from a password are wiped as soon
// as they are no longer needed, so a password hash — which for SRP is
// password-equivalent — does not linger in memory until the garbage collector
// gets to it. big.Int values cannot be wiped this way.
func wipe(slices ...[]byte) {
	for _, s := range slices {
		clear(s)
		runtime.KeepAlive(s)
	}
}

func xorBytes(a, b []byte) []byte {
	n := min(len(a), len(b))
	out := make([]byte, n)
	for i := range n {
		out[i] = a[i] ^ b[i]
	}
	return out
}

func pad256(n *big.Int) []byte {
	b := n.Bytes()
	if len(b) > 256 {
		b = b[len(b)-256:]
	}
	if len(b) < 256 {
		padded := make([]byte, 256)
		copy(padded[256-len(b):], b)
		return padded
	}
	return b
}

// ComputePasswordHash derives the 2FA password hash using the MTProto SRP
// algorithm: SHA-256(salt2 + PBKDF2-HMAC-SHA512(SHA-256(salt2 + SHA-256(salt1 +
// password + salt1) + salt2), salt1, 100000) + salt2). Returns a 32-byte hash.
//
// This function uses PBKDF2 with 100,000 iterations and is expensive.
//
// The result is as sensitive as the password: whoever holds it can
// authenticate. The caller owns it and must wipe it once done, so it must
// not be cached. ComputeSRPBytes wipes its own copy; the big.Int most callers
// build from the hash cannot be wiped at all.
//
// A Go string cannot be wiped. Callers who keep the password out of one
// should use ComputePasswordHashBytes, whose password argument is used in
// place and left untouched.
//
// See https://core.telegram.org/api/srp#checking-the-password-with-srp.
func ComputePasswordHash(password string, salt1, salt2 []byte) []byte {
	// The conversion copies; only the copy can be wiped.
	pw := []byte(password)
	defer wipe(pw)
	return ComputePasswordHashBytes(pw, salt1, salt2)
}

// ComputePasswordHashBytes is ComputePasswordHash for a password held in
// bytes (see securemem), which never has to become a Go string. password is
// used in place and left untouched.
func ComputePasswordHashBytes(password, salt1, salt2 []byte) []byte {
	hash1 := secretSum(salt1, password, salt1)
	defer wipe(hash1)
	hash2 := secretSum(salt2, hash1, salt2)
	defer wipe(hash2)
	hash3 := pbkdf2.Key(hash2, salt1, 100000, 64, sha512.New)
	defer wipe(hash3)
	return secretSum(salt2, hash3, salt2)
}

// SRPResult holds the output of the Secure Remote Password computation for
// two-factor authentication.
type SRPResult struct {
	SrpID int64
	A     []byte
	M1    []byte
}

// ValidateSRPPrime checks that p is the expected safe 2048-bit SRP prime: both
// p and (p-1)/2 must be prime. Uses 20 rounds of Miller-Rabin, matching the
// hardening applied to the DH-exchange prime by ValidateDHPrime.
//
// Telegram publishes a fixed SRP prime; a server returning anything else is
// either broken or malicious. Rejecting it prevents small-subgroup and
// fake-prime attacks on 2FA. See https://core.telegram.org/api/srp.
func ValidateSRPPrime(p *big.Int) bool {
	if p.BitLen() != 2048 {
		return false
	}
	if !p.ProbablyPrime(20) {
		return false
	}
	// Check that (p-1)/2 is also prime (safe prime / Sophie Germain).
	pMinus1Over2 := new(big.Int).Sub(p, big.NewInt(1))
	pMinus1Over2.Rsh(pMinus1Over2, 1)
	return pMinus1Over2.ProbablyPrime(20)
}

// ComputeSRP performs the client side of the Secure Remote Password protocol
// for two-factor authentication. Parameters salt1 and salt2 are server-provided
// salts, g is the SRP generator, p is the SRP prime, srpB is the server's
// public ephemeral value, srpID identifies the SRP session, and password is the
// user's 2FA password.
//
// p and g are validated before any computation: p must be the expected safe
// 2048-bit prime (see ValidateSRPPrime) and g must be in [2,7]. This is
// defense-in-depth — the same validation the DH-exchange path applies via
// ValidateDHPrime/ValidateGA — and fails closed on attacker-controlled input.
//
// Returns an SRPResult containing the session ID, the client's public ephemeral
// A, and the proof M1. Returns an error if the parameters are invalid or if
// secure random generation fails.
//
// A Go string cannot be wiped; ComputeSRPBytes takes the password as bytes.
//
// See https://core.telegram.org/api/srp.
func ComputeSRP(salt1, salt2 []byte, g *big.Int, p *big.Int, srpB []byte, srpID int64, password string) (*SRPResult, error) {
	// The conversion copies; only the copy can be wiped.
	pw := []byte(password)
	defer wipe(pw)
	return ComputeSRPBytes(salt1, salt2, g, p, srpB, srpID, pw)
}

// ComputeSRPBytes is ComputeSRP for a password held in bytes (see
// securemem). password is used in place and left untouched. Every []byte
// derived from it is wiped before returning; the big.Int intermediates
// (x, the private exponent a, the shared secret) remain until garbage
// collected, as math/big offers no way to clear them.
func ComputeSRPBytes(salt1, salt2 []byte, g *big.Int, p *big.Int, srpB []byte, srpID int64, password []byte) (*SRPResult, error) {
	return computeSRP(salt1, salt2, g, p, srpB, srpID, password, rand.Reader)
}

// computeSRP is ComputeSRPBytes with the private exponent's randomness
// injected, so tests can compare variants under identical draws.
func computeSRP(salt1, salt2 []byte, g *big.Int, p *big.Int, srpB []byte, srpID int64, password []byte, random io.Reader) (*SRPResult, error) {
	// Reject attacker-controlled p/g before touching them. A non-safe or
	// non-2048-bit p enables small-subgroup / fake-prime attacks that can
	// recover the password or forge the SRP proof; g outside [2,7] is never
	// sent by Telegram and would weaken the exchange (e.g. g=1 collapses g^x).
	if !ValidateSRPPrime(p) {
		return nil, fmt.Errorf("srp: invalid prime")
	}
	if g.Cmp(big.NewInt(2)) < 0 || g.Cmp(big.NewInt(7)) > 0 {
		return nil, fmt.Errorf("srp: invalid generator")
	}

	xBytes := ComputePasswordHashBytes(password, salt1, salt2)
	defer wipe(xBytes)
	x := new(big.Int).SetBytes(xBytes)

	gBytes := pad256(g)
	pBytes := p.Bytes()
	k := new(big.Int).SetBytes(secretSum(pBytes, gBytes))

	gX := new(big.Int).Exp(g, x, p)
	kgX := new(big.Int).Mul(k, gX)
	kgX.Mod(kgX, p)

	B := new(big.Int).SetBytes(srpB)

	// Reject a server B outside (1, p-1): such values (0, 1, p, p-1, multiples of
	// p) force the shared secret to a value the server controls or predicts,
	// breaking the SRP zero-knowledge property. See https://core.telegram.org/api/srp.
	pMinus1 := new(big.Int).Sub(p, big.NewInt(1))
	if B.Cmp(big.NewInt(1)) <= 0 || B.Cmp(pMinus1) >= 0 {
		return nil, fmt.Errorf("srp: server B out of range")
	}

	var a *big.Int
	var A *big.Int
	var ABytes []byte
	var u *big.Int

	for {
		aBytes := make([]byte, 256)
		if _, err := io.ReadFull(random, aBytes); err != nil {
			wipe(aBytes)
			return nil, err
		}
		a = new(big.Int).SetBytes(aBytes)
		wipe(aBytes)
		A = new(big.Int).Exp(g, a, p)
		ABytes = pad256(A)

		uBytes := secretSum(ABytes, pad256(B))
		u = new(big.Int).SetBytes(uBytes)
		wipe(uBytes)
		if u.Sign() > 0 {
			break
		}
	}

	gB := new(big.Int).Sub(B, kgX)
	gB.Mod(gB, p)

	ux := new(big.Int).Mul(u, x)
	ax := new(big.Int).Add(a, ux)
	S := new(big.Int).Exp(gB, ax, p)
	SBytes := pad256(S)
	K := secretSum(SBytes)
	wipe(SBytes)

	M1 := secretSum(
		xorBytes(secretSum(pBytes), secretSum(gBytes)),
		secretSum(salt1),
		secretSum(salt2),
		ABytes,
		srpB,
		K,
	)
	wipe(K)

	return &SRPResult{
		SrpID: srpID,
		A:     ABytes,
		M1:    M1,
	}, nil
}
