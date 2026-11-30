//go:build linux

package securemem

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/unix"
)

// vmFlagsOf returns the VmFlags line of the /proc/self/smaps range holding b
// and whether such a range exists at all: the kernel's own view of that
// memory. "lo" marks locked pages and "dd" pages excluded from core dumps.
func vmFlagsOf(b []byte) (string, bool) {
	data, err := os.ReadFile("/proc/self/smaps")
	if err != nil {
		return "", false
	}
	addr := uint64(uintptr(unsafe.Pointer(&b[0])))
	inRange := false
	for _, line := range strings.Split(string(data), "\n") {
		var lo, hi uint64
		if n, _ := fmt.Sscanf(line, "%x-%x", &lo, &hi); n == 2 {
			inRange = addr >= lo && addr < hi
			continue
		}
		if inRange && strings.HasPrefix(line, "VmFlags:") {
			return line, true
		}
	}
	return "", false
}

func vmFlags(t *testing.T, b []byte) string {
	t.Helper()
	flags, found := vmFlagsOf(b)
	if !found {
		t.Skip("buffer's address range not found in smaps")
	}
	return flags
}

func hasFlag(flags, want string) bool {
	for _, flag := range strings.Fields(flags)[1:] {
		if flag == want {
			return true
		}
	}
	return false
}

// What the kernel sees: a Buffer's pages are locked and not dumpable, and
// Destroy gives both up. Every other test destroys its buffers, so nothing
// else keeps this range's VMA locked.
func TestBufferPagesAreLockedAndNotDumpableUntilDestroyed(t *testing.T) {
	probe := make([]byte, 4096)
	if err := unix.Mlock(probe); err != nil {
		t.Skipf("mlock not permitted in this environment: %v", err)
	}
	_ = unix.Munlock(probe)

	s := New(4096)
	alias := s.Bytes()
	flags := vmFlags(t, alias)
	if !hasFlag(flags, "lo") {
		t.Fatalf("buffer range is not locked: %q", flags)
	}
	if !hasFlag(flags, "dd") {
		t.Fatalf("buffer range is still dumpable: %q", flags)
	}

	s.Destroy()
	// The mapping is gone, so there is nothing left that could be locked or
	// dumped. alias still holds the address; looking it up must find nothing.
	if flags, found := vmFlagsOf(alias); found {
		t.Fatalf("destroyed buffer is still mapped: %q", flags)
	}
}

// requireMlock skips when this environment does not let the process lock
// memory, so the tests below assert what the kernel does rather than what the
// code intends.
func requireMlock(t *testing.T) {
	t.Helper()
	probe := make([]byte, 4096)
	if err := unix.Mlock(probe); err != nil {
		t.Skipf("mlock not permitted in this environment: %v", err)
	}
	_ = unix.Munlock(probe)
}

// Real passwords are a few dozen bytes. When Buffers lived in Go's heap their
// addresses were unaligned, madvise rejected them, and only a page-sized
// buffer was ever excluded from core dumps.
func TestPasswordSizedBuffersAreLockedAndNotDumpable(t *testing.T) {
	requireMlock(t)
	for _, size := range []int{1, 16, 24, 32, 48, 64, 96, 128, 256, 4095, 4097, 5000} {
		s := New(size)
		if !s.Locked() {
			t.Errorf("New(%d) is not locked", size)
		}
		flags := vmFlags(t, s.Bytes())
		if !hasFlag(flags, "lo") {
			t.Errorf("New(%d): buffer range is not locked: %q", size, flags)
		}
		if !hasFlag(flags, "dd") {
			t.Errorf("New(%d): buffer range is still dumpable: %q", size, flags)
		}
		s.Destroy()
	}
}

// mlock is not reference-counted per allocation: it is a property of the
// pages. Buffers of the same size used to share a page in Go's heap, so
// destroying one unlocked every buffer beside it while Locked() still
// reported true. One mapping per Buffer keeps them independent.
func TestDestroyingOneBufferLeavesTheOthersLocked(t *testing.T) {
	requireMlock(t)
	buffers := make([]*Buffer, 64)
	for i := range buffers {
		buffers[i] = FromBytes([]byte("a password of thirty-six bytes!!"))
	}
	buffers[17].Destroy()
	for i, b := range buffers {
		if i == 17 {
			continue
		}
		if !b.Locked() {
			t.Errorf("buffer %d reports itself unlocked after a sibling was destroyed", i)
		}
		if flags := vmFlags(t, b.Bytes()); !hasFlag(flags, "lo") {
			t.Fatalf("buffer %d lost its lock when a sibling was destroyed: %q", i, flags)
		}
		b.Destroy()
	}
}

// Destroy must give the page back: a long-lived process that locks and
// destroys many passwords must not run into RLIMIT_MEMLOCK.
func TestDestroyReleasesTheLock(t *testing.T) {
	requireMlock(t)
	const secret = "a password of thirty-six bytes!!"
	// Warm up, so lazily created runtime state is not mistaken for growth.
	for i := 0; i < 16; i++ {
		FromBytes([]byte(secret)).Destroy()
	}
	before := lockedKib(t)
	for i := 0; i < 256; i++ {
		FromBytes([]byte(secret)).Destroy()
	}
	if after := lockedKib(t); after > before {
		t.Errorf("locked memory grew from %d KiB to %d KiB over 256 create/destroy cycles", before, after)
	}
}

// lockedKib reads this process's locked memory from /proc/self/status.
func lockedKib(t *testing.T) int64 {
	t.Helper()
	status, err := os.ReadFile("/proc/self/status")
	if err != nil {
		t.Skipf("/proc/self/status unreadable: %v", err)
	}
	for _, line := range strings.Split(string(status), "\n") {
		var kib int64
		if n, _ := fmt.Sscanf(line, "VmLck: %d kB", &kib); n == 1 {
			return kib
		}
	}
	t.Skip("VmLck not found in /proc/self/status")
	return 0
}
