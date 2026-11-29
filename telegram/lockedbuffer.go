package telegram

import "github.com/mtgo-labs/mtgo/internal/securemem"

// LockedBuffer is a secret kept in memory that is not swapped out and, on
// Linux, not written to core dumps, and is wiped by Destroy. Use it to keep a
// 2FA password out of Go strings, which cannot be wiped:
//
//	buf := telegram.LockedBufferFromBytes([]byte(password))
//	defer buf.Destroy()
//	user, err := client.CheckPasswordBytes(ctx, buf.Bytes())
//
// Locking is best effort: where the OS refuses (see Locked) or on platforms
// without mlock, the buffer is ordinary memory that Destroy still wipes. It
// cannot retract copies that already exist.
type LockedBuffer = securemem.Buffer

// NewLockedBuffer returns a zero-filled LockedBuffer of size bytes.
func NewLockedBuffer(size int) *LockedBuffer { return securemem.New(size) }

// LockedBufferFromBytes moves b into a LockedBuffer and wipes b, so the
// secret ends up in one place only.
func LockedBufferFromBytes(b []byte) *LockedBuffer { return securemem.FromBytes(b) }
