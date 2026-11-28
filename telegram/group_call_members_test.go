package telegram

import (
	"testing"

	"github.com/mtgo-labs/mtgo/tg"
)

func TestGetCallMembers(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})
	call := &tg.InputGroupCall{ID: 1, AccessHash: 2}
	inv.setResult(tg.ChannelsGetFullChannelTypeID, channelFullWithCall(call))
	inv.setResult(tg.PhoneGetGroupParticipantsTypeID, &tg.PhoneGroupParticipants{
		Count: 1,
		Participants: []*tg.GroupCallParticipant{{
			Peer:       &tg.PeerUser{UserID: 7},
			Muted:      true,
			JustJoined: true,
		}},
		Users: []tg.UserClass{&tg.User{ID: 7, FirstName: "Ann"}},
	})

	members, err := c.GetCallMembers(t.Context(), testForumChat, 0)
	if err != nil {
		t.Fatalf("GetCallMembers: %v", err)
	}
	if len(members) != 1 || !members[0].IsMuted || !members[0].IsJustJoined {
		t.Fatalf("members = %+v", members)
	}
	if members[0].Chat == nil || members[0].Chat.ID != 7 || members[0].Chat.FirstName != "Ann" {
		t.Fatalf("chat = %+v", members[0].Chat)
	}
	req, ok := inv.lastCall().(*tg.PhoneGetGroupParticipantsRequest)
	if !ok || req.Call == nil || req.Limit != groupParticipantsPageSize || req.Offset != "" {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	if inv.callCount() != 2 {
		t.Fatalf("calls = %d", inv.callCount())
	}
}

func channelFullWithCall(call tg.InputGroupCallClass) *tg.ChannelFull {
	full := &tg.ChannelFull{}
	full.Call = call
	return full
}

func TestGetCallMembersPaginates(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})
	first := &tg.PhoneGroupParticipants{
		Count:        2,
		Participants: []*tg.GroupCallParticipant{{Peer: &tg.PeerUser{UserID: 7}}},
		NextOffset:   "page2",
	}
	second := &tg.PhoneGroupParticipants{
		Participants: []*tg.GroupCallParticipant{{Peer: &tg.PeerUser{UserID: 8}}},
	}
	paged := &pagedInvoker{Invoker: inv, pages: []tg.TLObject{
		channelFullWithCall(&tg.InputGroupCall{ID: 1, AccessHash: 2}), first, second,
	}}
	c.testInvoker = paged

	members, err := c.GetCallMembers(t.Context(), testForumChat, 0)
	if err != nil {
		t.Fatalf("GetCallMembers: %v", err)
	}
	if len(members) != 2 || len(paged.inputs) != 3 {
		t.Fatalf("members = %d calls = %d", len(members), len(paged.inputs))
	}
	req, ok := paged.inputs[1].(*tg.PhoneGetGroupParticipantsRequest)
	if !ok || req.Offset != "page2" {
		t.Fatalf("second request = %#v", paged.inputs[1])
	}
}
