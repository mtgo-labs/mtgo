//go:build unix

package securemem

import "golang.org/x/sys/unix"

// mlockSupported reports whether this platform can pin memory.
const mlockSupported = true

// lockMemory returns size bytes of private, page-aligned memory, locked
// against swapping and, where the kernel supports it, excluded from core
// dumps. On a refusal it returns ordinary, unlocked memory: Destroy still
// wipes it, but it may be swapped, so Locked reports false.
//
// The mapping is the unit of locking. mlock and munlock act on whole pages
// and are not reference-counted, so buffers carved out of Go's heap shared
// their pages with whatever else the allocator put there: destroying one
// silently unlocked its neighbours. A page-aligned mapping also satisfies
// madvise, which rejects unaligned addresses.
func lockMemory(size int) (b []byte, locked bool) {
	page := unix.Getpagesize()
	length := ((size + page - 1) / page) * page
	mem, err := unix.Mmap(-1, 0, length, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_PRIVATE|unix.MAP_ANON)
	if err != nil {
		return make([]byte, size), false
	}
	if err := unix.Mlock(mem); err != nil {
		_ = unix.Munmap(mem)
		return make([]byte, size), false
	}
	excludeFromDumps(mem)
	return mem[:size], true
}

// unlockMemory releases memory obtained from lockMemory. b's capacity still
// spans the whole mapping, which Munmap needs.
func unlockMemory(b []byte) {
	_ = unix.Munmap(b[:cap(b)])
}
