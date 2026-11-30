// Package securemem holds secrets in memory that is not swapped out and, on
// Linux, not written to core dumps, and wipes them once they are no longer
// needed.
//
// It is hardening with limits, not a sandbox. Each Buffer is a private,
// page-aligned mapping of its own: that is what lets the kernel lock it and
// exclude it from dumps, and what keeps destroying one buffer from unlocking
// another. Locking is best effort: it needs no cgo or third-party dependency,
// falls back to ordinary memory where the OS refuses (Locked reports which),
// and nothing here can retract copies that already exist — a password that
// has been a Go string, for instance. What it does guarantee is that the
// bytes handed to it are zeroed and released by Destroy rather than left for
// the garbage collector.
package securemem

import "runtime"

// Buffer is a byte slice kept in locked memory until Destroy.
type Buffer struct {
	b      []byte
	locked bool
}

// New returns a zero-filled Buffer of size bytes.
func New(size int) *Buffer {
	if size <= 0 {
		return &Buffer{b: make([]byte, 0)}
	}
	mem, locked := lockMemory(size)
	return &Buffer{b: mem, locked: locked}
}

// FromBytes moves b into a Buffer and wipes b, so the secret ends up in one
// place only. It is the way to adopt a secret that arrived as a []byte.
func FromBytes(b []byte) *Buffer {
	buf := New(len(b))
	copy(buf.b, b)
	wipe(b)
	return buf
}

// Bytes returns the secret. The slice aliases the Buffer's memory: do not
// retain it past Destroy. It returns nil once the Buffer is destroyed.
func (s *Buffer) Bytes() []byte { return s.b }

// Len returns the secret's length in bytes.
func (s *Buffer) Len() int { return len(s.b) }

// Locked reports whether the OS agreed to keep the memory resident, which
// keeps it out of swap. A false result means the secret sits in ordinary
// memory: callers that promised the user a locked password should say so.
func (s *Buffer) Locked() bool { return s.locked }

// Destroy zeroes the secret and releases the lock. Bytes returns nil
// afterwards, and memory handed out earlier is no longer accessible. It is
// safe to call more than once.
func (s *Buffer) Destroy() {
	if s.b == nil {
		return
	}
	wipe(s.b)
	unlockMemory(s.b)
	s.b = nil
	s.locked = false
}

// wipe zeroes b. The KeepAlive keeps the write observable: without it the
// compiler is free to discard stores to memory it can prove unreachable.
func wipe(b []byte) {
	clear(b)
	runtime.KeepAlive(b)
}
