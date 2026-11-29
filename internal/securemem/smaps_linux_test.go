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

// vmFlags returns the VmFlags line of the /proc/self/smaps range holding b:
// the kernel's own view of that memory. "lo" marks locked pages and "dd"
// pages excluded from core dumps.
func vmFlags(t *testing.T, b []byte) string {
	t.Helper()
	data, err := os.ReadFile("/proc/self/smaps")
	if err != nil {
		t.Skipf("/proc/self/smaps unreadable: %v", err)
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
			return line
		}
	}
	t.Skip("buffer's address range not found in smaps")
	return ""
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
	// alias still addresses the same, now freed memory.
	if flags := vmFlags(t, alias); hasFlag(flags, "lo") {
		t.Fatalf("buffer range is still locked after Destroy: %q", flags)
	}
}
