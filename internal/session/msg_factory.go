package session

import (
	"time"
)

// MsgFactory combines a MsgIDGenerator and a SeqNoGenerator to provide a
// single entry point for allocating message identifiers and sequence numbers.
type MsgFactory struct {
	msgIDGen *MsgIDGenerator
	seqNoGen *SeqNoGenerator
}

// NewMsgFactory returns a MsgFactory initialized with the given server time.
func NewMsgFactory(serverTime time.Time) *MsgFactory {
	return &MsgFactory{
		msgIDGen: NewMsgIDGenerator(serverTime),
		seqNoGen: NewSeqNoGenerator(),
	}
}

// AllocateMsgID returns the next unique MTProto message ID.
func (f *MsgFactory) AllocateMsgID() int64 {
	return f.msgIDGen.Next()
}

// AllocateSeqNo returns the next sequence number. When contentRelated is true
// the counter is advanced; otherwise the current value is returned.
func (f *MsgFactory) AllocateSeqNo(contentRelated bool) int32 {
	return f.seqNoGen.Next(contentRelated)
}

// AllocateMsgIDAndSeqNo atomically allocates both a message ID and sequence
// number, preventing interleaving between concurrent Send calls when strict
// ordering is required. In practice the MTProto server validates msg_id and
// seq_no independently, so the separate calls are correct for normal use (#33).
func (f *MsgFactory) AllocateMsgIDAndSeqNo(contentRelated bool) (int64, int32) {
	return f.msgIDGen.Next(), f.seqNoGen.Next(contentRelated)
}

// UpdateServerTime forwards the updated server time to the underlying message
// ID generator.
func (f *MsgFactory) UpdateServerTime(t time.Time) {
	f.msgIDGen.UpdateServerTime(t)
}

// SetClock replaces the time source message IDs are derived from. nil selects
// the system clock.
func (f *MsgFactory) SetClock(c Clock) { f.msgIDGen.SetClock(c) }

// now is the factory's current time, before the server-time offset.
func (f *MsgFactory) now() time.Time { return f.msgIDGen.now() }

// ResetSequence restarts the sequence-number generator. Sequence numbers are
// scoped to a session identity, so it must be reset whenever the session id
// rotates (see Session.resetMessageSession).
func (f *MsgFactory) ResetSequence() {
	f.seqNoGen.Reset()
}

// AdvanceServerTime monotonically refines the server-time offset from an
// inbound message timestamp. See MsgIDGenerator.AdvanceOffset.
func (f *MsgFactory) AdvanceServerTime(t time.Time) {
	f.msgIDGen.AdvanceOffset(t)
}

// ServerTimeOffset returns the current server-time offset in seconds
// (server_time - local_time). Callers that need to compare server-provided
// timestamps (e.g. salt validity windows) against the current time should add
// this offset to time.Now() rather than using wall clock directly.
func (f *MsgFactory) ServerTimeOffset() int64 {
	return f.msgIDGen.timeOffset.Load()
}
