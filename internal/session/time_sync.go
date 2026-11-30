package session

import (
	"encoding/binary"

	"github.com/mtgo-labs/mtgo/tg"
)

// timeSyncConstructors are the service messages that carry the server's time.
var timeSyncConstructors = map[uint32]bool{
	tg.BadMsgNotificationTypeID: true,
	tg.BadServerSaltTypeID:      true,
	tg.NewSessionCreatedTypeID:  true,
}

func isTimeSyncMessage(body []byte) bool {
	return len(body) >= 4 && timeSyncConstructors[binary.LittleEndian.Uint32(body)]
}

// firstChildOf parses the first message of a msg_container body (the bytes
// after the constructor) and returns what follows it as rest.
func firstChildOf(body []byte) (msgID int64, seqNo uint32, msg, rest []byte, ok bool) {
	if len(body) < 20 {
		return 0, 0, nil, nil, false
	}
	count := binary.LittleEndian.Uint32(body[:4])
	length := int(binary.LittleEndian.Uint32(body[16:20]))
	if count == 0 || length < 0 || 20+length > len(body) {
		return 0, 0, nil, nil, false
	}
	return int64(binary.LittleEndian.Uint64(body[4:12])), binary.LittleEndian.Uint32(body[12:16]),
		body[20 : 20+length], body[20+length:], true
}

// correctServerTime lets the messages that carry the server's time through
// the msg_id time check and reports whether raw may now be processed.
//
// A time-sync message at top level is accepted with the window waived; its
// handler does the correction. A container is accepted when its first child
// is such a message ("this message could be the first one in a container
// that includes other messages"): that child is handled here, the
// container's own msg_id is re-checked against the corrected clock, and the
// child is removed from raw so the normal path does not process it twice.
func (s *Session) correctServerTime(raw *tg.MTProtoMessageRaw) bool {
	if isTimeSyncMessage(raw.BodyRaw) {
		valid, _ := s.msgIDValidator.CheckIgnoringWindow(raw.MsgID)
		return valid
	}
	if len(raw.BodyRaw) < 24 || binary.LittleEndian.Uint32(raw.BodyRaw[:4]) != tg.MsgContainerID {
		return false
	}
	msgID, seqNo, msg, rest, ok := firstChildOf(raw.BodyRaw[4:])
	if !ok || !isTimeSyncMessage(msg) {
		return false
	}
	if valid, _ := s.msgIDValidator.CheckIgnoringWindow(msgID); !valid {
		return false
	}
	if requiresAck(seqNo) {
		s.addAck(msgID)
	}
	s.handleRawPacket(msgID, msg)
	// Every server msg_id is stamped in server time; moving the reference
	// forward to it is what makes the container's own id valid.
	s.msgFactory.AdvanceServerTime(serverTimeOf(msgID))

	valid, _ := s.msgIDValidator.CheckWithReason(raw.MsgID)
	if !valid {
		return false
	}
	// Remove the handled child.
	shrunk := make([]byte, 0, 8+len(rest))
	shrunk = binary.LittleEndian.AppendUint32(shrunk, tg.MsgContainerID)
	shrunk = binary.LittleEndian.AppendUint32(shrunk, binary.LittleEndian.Uint32(raw.BodyRaw[4:8])-1)
	raw.BodyRaw = append(shrunk, rest...)
	return true
}
