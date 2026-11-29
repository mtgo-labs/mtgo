//go:build unix

package securemem

import "golang.org/x/sys/unix"

// mlockSupported reports whether this platform can pin memory.
const mlockSupported = true

// lockMemory pins b's pages in RAM and keeps them out of core dumps where the
// kernel supports that. It reports only whether the pin took; dump
// exclusion is advisory and may be unavailable.
func lockMemory(b []byte) bool {
	if err := unix.Mlock(b); err != nil {
		return false
	}
	excludeFromDumps(b)
	return true
}

func unlockMemory(b []byte) {
	_ = unix.Munlock(b)
}
