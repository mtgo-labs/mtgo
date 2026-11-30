package crypto

import (
	"math/big"
	"testing"
	"time"
)

func TestDecompose(t *testing.T) {
	tests := []struct {
		pq    int64
		wantP int64
		wantQ int64
	}{
		{6, 2, 3},
		{15, 3, 5},
		{35, 5, 7},
		{77, 7, 11},
		{143, 11, 13},
		{221, 13, 17},
		{1000001, 101, 9901},
	}

	for _, tt := range tests {
		p := Decompose(tt.pq)
		if p != tt.wantP {
			t.Fatalf("Decompose(%d) = %d, want %d", tt.pq, p, tt.wantP)
		}
	}
}

func TestDecomposeEven(t *testing.T) {
	if Decompose(4) != 2 {
		t.Fatalf("Decompose(4) should return 2")
	}
	if Decompose(100) != 2 {
		t.Fatalf("Decompose(100) should return 2")
	}
}

func TestDecomposeRejectsInvalidInput(t *testing.T) {
	for _, pq := range []int64{-1, 0, 1, 2, 3} {
		if got := Decompose(pq); got != 0 {
			t.Fatalf("Decompose(%d) = %d, want 0", pq, got)
		}
	}
}

func TestDecomposeLarge(t *testing.T) {
	p, q := int64(104729), int64(104743)
	pq := p * q
	factor := Decompose(pq)
	if factor != p {
		t.Fatalf("Decompose(%d) = %d, want %d", pq, factor, p)
	}
}

func TestCurrentDHPrime(t *testing.T) {
	if currentDHPrime.Sign() <= 0 {
		t.Fatal("CurrentDHPrime must be positive")
	}
	if currentDHPrime.BitLen() != 2048 {
		t.Fatalf("CurrentDHPrime bit length: got %d, want 2048", currentDHPrime.BitLen())
	}
}

func TestCurrentDHPrimeIsPrime(t *testing.T) {
	if !currentDHPrime.ProbablyPrime(64) {
		t.Fatal("CurrentDHPrime is not prime")
	}
}

// A value that is not a semiprime never yields a factor. The search must give
// up within its budget instead of doubling its step count forever.
func TestDecomposeGivesUpOnPrime(t *testing.T) {
	started := time.Now()
	if got := Decompose(1000003); got != 0 {
		t.Fatalf("Decompose(prime 1000003) = %d, want 0", got)
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("Decompose spent %v on a prime", elapsed)
	}
}

// The budget must be large enough for the semiprimes the handshake produces:
// two 32-bit factors are the hardest case.
func TestDecomposeBudgetCoversHardSemiprimes(t *testing.T) {
	// The hardest semiprime that fits an int64: the square of the largest
	// prime not above sqrt(2^63).
	p := big.NewInt(3037000499)
	for !p.ProbablyPrime(20) {
		p.Sub(p, big.NewInt(1))
	}
	pq := new(big.Int).Mul(p, p)
	started := time.Now()
	if got := Decompose(pq.Int64()); got != p.Int64() {
		t.Fatalf("Decompose(%d) = %d, want %d", pq, got, p)
	}
	t.Logf("factored two ~2^32 primes in %v", time.Since(started).Round(time.Millisecond))
}
