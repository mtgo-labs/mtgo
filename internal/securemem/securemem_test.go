package securemem

import (
	"bytes"
	"testing"
)

func TestNewIsZeroed(t *testing.T) {
	s := New(4096)
	defer s.Destroy()
	if s.Len() != 4096 {
		t.Fatalf("Len = %d, want 4096", s.Len())
	}
	if !bytes.Equal(s.Bytes(), make([]byte, 4096)) {
		t.Fatal("New did not return zeroed memory")
	}

	empty := New(-1)
	defer empty.Destroy()
	if empty.Len() != 0 || empty.Bytes() == nil {
		t.Fatalf("New(-1) = %d bytes, want an empty buffer", empty.Len())
	}
}

// FromBytes adopts the secret and leaves nothing behind in the source.
func TestFromBytesWipesSource(t *testing.T) {
	src := []byte("correct horse battery staple")
	s := FromBytes(src)
	defer s.Destroy()
	if string(s.Bytes()) != "correct horse battery staple" {
		t.Fatalf("buffer holds %q", s.Bytes())
	}
	if !bytes.Equal(src, make([]byte, len(src))) {
		t.Fatalf("source still holds %q after FromBytes", src)
	}
}

func TestDestroyWipesReleasesAndIsIdempotent(t *testing.T) {
	s := FromBytes([]byte("hunter2"))
	alias := s.Bytes()
	s.Destroy()

	if s.Bytes() != nil || s.Len() != 0 {
		t.Fatalf("destroyed buffer still exposes %d bytes", s.Len())
	}
	if !bytes.Equal(alias, make([]byte, len(alias))) {
		t.Fatalf("destroyed buffer still holds %q", alias)
	}
	if s.Locked() {
		t.Fatal("destroyed buffer reports itself locked")
	}
	s.Destroy() // must not panic
}

func TestLockedMatchesPlatform(t *testing.T) {
	s := New(4096)
	defer s.Destroy()
	if s.Locked() != mlockSupported {
		t.Fatalf("Locked() = %v, want %v on this platform", s.Locked(), mlockSupported)
	}

	empty := New(0)
	defer empty.Destroy()
	if empty.Locked() {
		t.Fatal("an empty buffer reports itself locked")
	}
}
