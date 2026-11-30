package tg

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestMsgContainer(t *testing.T) {
	inner := &mockTLObject{data: []byte{0x01}}
	msg1 := &MTProtoMessage{MsgID: 1, SeqNo: 0, Body: inner}
	msg2 := &MTProtoMessage{MsgID: 2, SeqNo: 0, Body: inner}

	container := &MsgContainer{Messages: []*MTProtoMessage{msg1, msg2}}

	var buf bytes.Buffer
	if err := container.Encode(&buf); err != nil {
		t.Fatal(err)
	}

	// The wire format starts with the constructor, then the count.
	if got := binary.LittleEndian.Uint32(buf.Bytes()[:4]); got != MsgContainerID {
		t.Fatalf("first 4 bytes = %#x, want the constructor %#x", got, MsgContainerID)
	}
	r := NewReader(buf.Bytes())
	defer ReleaseReader(r)
	obj, err := ReadTLObject(r) // decodes through the Registry, as a peer does
	if err != nil {
		t.Fatalf("a peer could not decode the container: %v", err)
	}
	decoded, ok := obj.(*MsgContainer)
	if !ok {
		t.Fatalf("decoded %T, want *MsgContainer", obj)
	}
	if len(decoded.Messages) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(decoded.Messages))
	}
	if decoded.Messages[0].MsgID != 1 || decoded.Messages[1].MsgID != 2 {
		t.Fatal("wrong message IDs")
	}
}

func TestMsgContainer_ConstructorID(t *testing.T) {
	c := &MsgContainer{}
	if c.ConstructorID() != 0x73F1F8DC {
		t.Fatalf("expected 0x73F1F8DC, got 0x%x", c.ConstructorID())
	}
}
