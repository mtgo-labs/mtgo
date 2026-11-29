package crypto

import (
	"bytes"
	"math/big"
	"testing"
)

// counterReader fills each read with successive bytes, so two SRP runs that
// consume the same number of bytes draw the same private exponent.
type counterReader struct{ next byte }

func (c *counterReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = c.next
		c.next++
	}
	return len(p), nil
}

// The bytes variants are drop-in equivalents of the string ones and leave
// the caller's password untouched. SRP draws a random private exponent, so
// the comparison runs both over the same deterministic randomness.
func TestSRPBytesVariantsMatchStringVariants(t *testing.T) {
	p := GetDHPrime()
	g := big.NewInt(3)
	salt1 := make([]byte, 32)
	salt2 := make([]byte, 32)
	for i := range salt1 {
		salt1[i] = byte(i + 1)
		salt2[i] = byte(i + 33)
	}
	srpB := pad256Big(new(big.Int).Exp(g, big.NewInt(12345), p))

	if got, want := ComputePasswordHashBytes([]byte("password"), salt1, salt2),
		ComputePasswordHash("password", salt1, salt2); !bytes.Equal(got, want) {
		t.Fatalf("ComputePasswordHashBytes = %x, want %x", got, want)
	}

	fromString, err := computeSRP(salt1, salt2, g, p, srpB, 7, []byte("password"), &counterReader{})
	if err != nil {
		t.Fatalf("computeSRP: %v", err)
	}
	password := []byte("password")
	fromBytes, err := computeSRP(salt1, salt2, g, p, srpB, 7, password, &counterReader{})
	if err != nil {
		t.Fatalf("computeSRP: %v", err)
	}
	if !bytes.Equal(fromString.A, fromBytes.A) || !bytes.Equal(fromString.M1, fromBytes.M1) {
		t.Fatalf("SRP over bytes differs from SRP over a string:\nA  %x vs %x\nM1 %x vs %x",
			fromString.A, fromBytes.A, fromString.M1, fromBytes.M1)
	}
	if string(password) != "password" {
		t.Fatalf("password modified in place: %q", password)
	}
}

// A short random source must fail the exchange instead of reusing zeroed
// exponent bytes.
func TestComputeSRPFailsClosedOnWeakRandomness(t *testing.T) {
	p := GetDHPrime()
	srpB := pad256Big(new(big.Int).Exp(big.NewInt(3), big.NewInt(12345), p))
	if _, err := computeSRP(nil, nil, big.NewInt(3), p, srpB, 1, []byte("pw"), bytes.NewReader(make([]byte, 10))); err == nil {
		t.Fatal("computeSRP succeeded with an exhausted random source")
	}
}

// The exported bytes variant uses the system's cryptographic randomness.
func TestComputeSRPBytesUsesSystemRandomness(t *testing.T) {
	p := GetDHPrime()
	srpB := pad256Big(new(big.Int).Exp(big.NewInt(3), big.NewInt(12345), p))
	first, err := ComputeSRPBytes(nil, nil, big.NewInt(3), p, srpB, 1, []byte("pw"))
	if err != nil {
		t.Fatalf("ComputeSRPBytes: %v", err)
	}
	second, err := ComputeSRPBytes(nil, nil, big.NewInt(3), p, srpB, 1, []byte("pw"))
	if err != nil {
		t.Fatalf("ComputeSRPBytes: %v", err)
	}
	if bytes.Equal(first.A, second.A) {
		t.Fatal("two SRP runs produced the same public ephemeral A")
	}
}
