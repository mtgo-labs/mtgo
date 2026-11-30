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

// warnIfUnlocked reports a secret buffer the OS would not lock. Destroy
// still wipes it, but it is ordinary memory meanwhile and may have reached
// swap, which is worth a log line rather than silence.
func (c *Client) warnIfUnlocked(buf *LockedBuffer) {
	if buf == nil || buf.Locked() || c.Log == nil {
		return
	}
	c.Log.Warnf("telegram: 2FA password buffer is not locked (the OS refused mlock); it may be swapped to disk")
}
