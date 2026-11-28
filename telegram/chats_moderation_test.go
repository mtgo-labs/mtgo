package telegram

import (
	"testing"

	"github.com/mtgo-labs/mtgo/internal/peerid"
	"github.com/mtgo-labs/mtgo/tg"
)

func TestAddChatMembersToChannel(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})
	c.CachePeer(3, &tg.InputPeerUser{UserID: 3, AccessHash: 30})
	c.CachePeer(4, &tg.InputPeerUser{UserID: 4, AccessHash: 40})
	inv.setResult(tg.ChannelsInviteToChannelTypeID, &tg.MessagesInvitedUsers{
		Updates:         &tg.Updates{},
		MissingInvitees: []*tg.MissingInvitee{{UserID: 4, PremiumWouldAllowInvite: true}},
	})

	failed, err := c.AddChatMembers(t.Context(), testForumChat, []int64{3, 4}, 0)
	if err != nil {
		t.Fatalf("AddChatMembers: %v", err)
	}
	if len(failed) != 1 || failed[0].UserID != 4 || !failed[0].PremiumWouldAllowInvite {
		t.Fatalf("failed = %+v", failed)
	}
	req, ok := inv.lastCall().(*tg.ChannelsInviteToChannelRequest)
	if !ok || len(req.Users) != 2 || inv.callCount() != 1 {
		t.Fatalf("request = %#v calls=%d", inv.lastCall(), inv.callCount())
	}
}

func TestAddChatMembersToBasicGroup(t *testing.T) {
	c, inv := newClientWithMock(t)
	group := peerid.MarkChat(77)
	c.CachePeer(group, &tg.InputPeerChat{ChatID: 77})
	c.CachePeer(3, &tg.InputPeerUser{UserID: 3, AccessHash: 30})
	c.CachePeer(4, &tg.InputPeerUser{UserID: 4, AccessHash: 40})
	inv.setResult(tg.MessagesAddChatUserTypeID, &tg.MessagesInvitedUsers{Updates: &tg.Updates{}})

	failed, err := c.AddChatMembers(t.Context(), group, []int64{3, 4}, 25)
	if err != nil {
		t.Fatalf("AddChatMembers: %v", err)
	}
	if len(failed) != 0 || inv.callCount() != 2 {
		t.Fatalf("failed = %+v calls=%d", failed, inv.callCount())
	}
	req, ok := inv.lastCall().(*tg.MessagesAddChatUserRequest)
	if !ok || req.ChatID != 77 || req.FwdLimit != 25 {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	if user, ok := req.UserID.(*tg.InputUser); !ok || user.UserID != 4 {
		t.Fatalf("user = %#v", req.UserID)
	}
}

func TestDeleteUserHistory(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})
	c.CachePeer(3, &tg.InputPeerUser{UserID: 3, AccessHash: 30})
	inv.setResult(tg.ChannelsDeleteParticipantHistoryTypeID, &tg.MessagesAffectedHistory{PTSCount: 4})

	deleted, err := c.DeleteUserHistory(t.Context(), testForumChat, 3)
	if err != nil || !deleted {
		t.Fatalf("DeleteUserHistory = %v, %v", deleted, err)
	}
	req, ok := inv.lastCall().(*tg.ChannelsDeleteParticipantHistoryRequest)
	if !ok {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	if participant, ok := req.Participant.(*tg.InputPeerUser); !ok || participant.UserID != 3 {
		t.Fatalf("participant = %#v", req.Participant)
	}

	inv.setResult(tg.ChannelsDeleteParticipantHistoryTypeID, &tg.MessagesAffectedHistory{})
	deleted, err = c.DeleteUserHistory(t.Context(), testForumChat, 3)
	if err != nil || deleted {
		t.Fatalf("DeleteUserHistory without permission = %v, %v", deleted, err)
	}
}

func TestDeleteParticipantReactionsRequireOneParticipant(t *testing.T) {
	c, _ := newClientWithMock(t)
	if err := c.DeleteAllMessageReactions(t.Context(), 10, 0, 0); err == nil {
		t.Fatal("DeleteAllMessageReactions without a participant succeeded")
	}
	if err := c.DeleteAllMessageReactions(t.Context(), 10, 3, -1000000000300); err == nil {
		t.Fatal("DeleteAllMessageReactions with both participants succeeded")
	}
	c.CachePeer(3, &tg.InputPeerUser{UserID: 3, AccessHash: 30})
	if err := c.DeleteMessageReaction(t.Context(), 10, 50, 0, 3); err == nil {
		t.Fatal("DeleteMessageReaction accepted a user as the actor chat")
	}
}

func TestDeleteParticipantReactions(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})
	c.CachePeer(3, &tg.InputPeerUser{UserID: 3, AccessHash: 30})
	actorChat := peerid.MarkChannel(300)
	c.CachePeer(actorChat, &tg.InputPeerChannel{ChannelID: 300, AccessHash: 9})

	if err := c.DeleteAllMessageReactions(t.Context(), testForumChat, 3, 0); err != nil {
		t.Fatalf("DeleteAllMessageReactions: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesDeleteParticipantReactionsRequest)
	if !ok {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	if participant, ok := req.Participant.(*tg.InputPeerUser); !ok || participant.UserID != 3 {
		t.Fatalf("participant = %#v", req.Participant)
	}

	if err := c.DeleteMessageReaction(t.Context(), testForumChat, 50, 0, actorChat); err != nil {
		t.Fatalf("DeleteMessageReaction: %v", err)
	}
	reaction, ok := inv.lastCall().(*tg.MessagesDeleteParticipantReactionRequest)
	if !ok || reaction.MsgID != 50 {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	if participant, ok := reaction.Participant.(*tg.InputPeerChannel); !ok || participant.ChannelID != 300 {
		t.Fatalf("participant = %#v", reaction.Participant)
	}
}

func TestSetChatMemberTag(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})
	c.CachePeer(3, &tg.InputPeerUser{UserID: 3, AccessHash: 30})

	if err := c.SetChatMemberTag(t.Context(), testForumChat, 3, "Cool guy"); err != nil {
		t.Fatalf("SetChatMemberTag: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesEditChatParticipantRankRequest)
	if !ok || req.Rank != "Cool guy" {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	if participant, ok := req.Participant.(*tg.InputPeerUser); !ok || participant.UserID != 3 {
		t.Fatalf("participant = %#v", req.Participant)
	}
}

func TestSetChatProtectedContent(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})

	if err := c.SetChatProtectedContent(t.Context(), testForumChat, true); err != nil {
		t.Fatalf("SetChatProtectedContent: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesToggleNoForwardsRequest)
	if !ok || !req.Enabled || req.RequestMsgID != 0 {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	if err := c.ProcessChatHasProtectedContentDisableRequest(t.Context(), testForumChat, 77, true); err != nil {
		t.Fatalf("ProcessChatHasProtectedContentDisableRequest: %v", err)
	}
	req, ok = inv.lastCall().(*tg.MessagesToggleNoForwardsRequest)
	if !ok || !req.Enabled || req.RequestMsgID != 77 {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestToggleJoinToSend(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})

	if err := c.ToggleJoinToSend(t.Context(), testForumChat, true); err != nil {
		t.Fatalf("ToggleJoinToSend: %v", err)
	}
	req, ok := inv.lastCall().(*tg.ChannelsToggleJoinToSendRequest)
	if !ok || !req.Enabled {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}
