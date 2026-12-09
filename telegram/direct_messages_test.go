package telegram

import (
	"context"
	"testing"

	"github.com/mtgo-labs/mtgo/tg"
)

func savedDialogsWithTopic() *tg.MessagesSavedDialogsSlice {
	return &tg.MessagesSavedDialogsSlice{
		Count: 1,
		Dialogs: []tg.SavedDialogClass{
			&tg.SavedDialog{Peer: &tg.PeerUser{UserID: 8}, TopMessage: 3},
			&tg.MonoForumDialog{
				Peer:                 &tg.PeerUser{UserID: 55},
				TopMessage:           9,
				ReadInboxMaxID:       7,
				ReadOutboxMaxID:      9,
				UnreadCount:          2,
				UnreadReactionsCount: 1,
			},
		},
		Messages: []tg.MessageClass{&tg.Message{ID: 9, PeerID: &tg.PeerUser{UserID: 55}, Message: "hi"}},
		Users:    []tg.UserClass{&tg.User{ID: 55, AccessHash: 7, FirstName: "Ann"}},
	}
}

// pagedInvoker answers the first calls from a fixed script and then falls
// back to the wrapped invoker. It records every request it saw.
type pagedInvoker struct {
	tg.Invoker
	pages  []tg.TLObject
	inputs []tg.TLObject
}

func (p *pagedInvoker) RPCInvoke(ctx context.Context, input tg.TLObject, decode func(*tg.Reader) (tg.TLObject, error)) (tg.TLObject, error) {
	p.inputs = append(p.inputs, input)
	if len(p.pages) == 0 {
		return p.Invoker.RPCInvoke(ctx, input, decode)
	}
	page := p.pages[0]
	p.pages = p.pages[1:]
	return page, nil
}

func TestGetDirectMessagesTopics(t *testing.T) {
	c, _ := newClientWithMock(t)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})
	paged := &pagedInvoker{Invoker: newMockMessagesInvoker(t), pages: []tg.TLObject{savedDialogsWithTopic(), &tg.MessagesSavedDialogs{}}}
	c.testInvoker = paged

	topics, err := c.GetDirectMessagesTopics(t.Context(), testForumChat, 0, true)
	if err != nil {
		t.Fatalf("GetDirectMessagesTopics: %v", err)
	}
	if len(topics) != 1 {
		t.Fatalf("topics = %+v", topics)
	}
	topic := topics[0]
	if topic.PeerID != 55 || topic.User == nil || topic.User.FirstName != "Ann" {
		t.Fatalf("topic = %+v", topic)
	}
	if topic.TopMessage == nil || topic.TopMessage.ID != 9 || topic.UnreadCount != 2 || topic.ReadInboxMaxID != 7 {
		t.Fatalf("topic state = %+v", topic)
	}
	// A zero limit reads every topic: the empty second page ends the listing.
	req, ok := paged.inputs[0].(*tg.MessagesGetSavedDialogsRequest)
	if !ok || !req.ExcludePinned || req.Limit != savedDialogsPageSize || len(paged.inputs) != 2 {
		t.Fatalf("request = %#v calls=%d", paged.inputs[0], len(paged.inputs))
	}
	if parent, ok := req.ParentPeer.(*tg.InputPeerChannel); !ok || parent.ChannelID != 200 {
		t.Fatalf("parent = %#v", req.ParentPeer)
	}
	next, ok := paged.inputs[1].(*tg.MessagesGetSavedDialogsRequest)
	if !ok || next.OffsetID != 9 || next.OffsetDate != 0 {
		t.Fatalf("second request = %#v, want it to continue after topic message 9", paged.inputs[1])
	}
	if offset, ok := next.OffsetPeer.(*tg.InputPeerUser); !ok || offset.UserID != 55 {
		t.Fatalf("second request offset peer = %#v, want user 55", next.OffsetPeer)
	}
}

func TestGetDirectMessagesTopicsPaginatesUpToLimit(t *testing.T) {
	c, _ := newClientWithMock(t)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})
	full := savedDialogsWithTopic()
	for i := 1; i < savedDialogsPageSize; i++ {
		userID := int64(1000 + i)
		full.Dialogs = append(full.Dialogs, &tg.MonoForumDialog{
			Peer:       &tg.PeerUser{UserID: userID},
			TopMessage: int32(userID),
		})
		full.Users = append(full.Users, &tg.User{ID: userID, AccessHash: userID * 2})
		full.Messages = append(full.Messages, &tg.Message{ID: int32(userID), Date: 1700000000, PeerID: &tg.PeerUser{UserID: userID}})
	}
	paged := &pagedInvoker{Invoker: newMockMessagesInvoker(t), pages: []tg.TLObject{full, savedDialogsWithTopic(), &tg.MessagesSavedDialogs{}}}
	c.testInvoker = paged

	topics, err := c.GetDirectMessagesTopics(t.Context(), testForumChat, 0, false)
	if err != nil {
		t.Fatalf("GetDirectMessagesTopics: %v", err)
	}
	// The listing only ends on the empty third page, even after a short one.
	if len(topics) != savedDialogsPageSize+1 || len(paged.inputs) != 3 {
		t.Fatalf("topics = %d, want %d; calls = %d", len(topics), savedDialogsPageSize+1, len(paged.inputs))
	}
	req, ok := paged.inputs[1].(*tg.MessagesGetSavedDialogsRequest)
	if !ok || req.OffsetID != 1099 || req.OffsetDate != 1700000000 {
		t.Fatalf("second request = %#v", paged.inputs[1])
	}
	if offset, ok := req.OffsetPeer.(*tg.InputPeerUser); !ok || offset.UserID != 1099 || offset.AccessHash != 2198 {
		t.Fatalf("offset peer = %#v", req.OffsetPeer)
	}
}

func TestGetDirectMessagesTopicsStopsAtLimit(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})
	inv.setResult(tg.MessagesGetSavedDialogsTypeID, savedDialogsWithTopic())

	topics, err := c.GetDirectMessagesTopics(t.Context(), testForumChat, 1, false)
	if err != nil {
		t.Fatalf("GetDirectMessagesTopics: %v", err)
	}
	if len(topics) != 1 || inv.callCount() != 1 {
		t.Fatalf("topics = %d calls = %d", len(topics), inv.callCount())
	}
	req, ok := inv.lastCall().(*tg.MessagesGetSavedDialogsRequest)
	if !ok || req.Limit != 1 {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestGetDirectMessagesTopicsByID(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})
	c.CachePeer(55, &tg.InputPeerUser{UserID: 55, AccessHash: 7})
	inv.setResult(tg.MessagesGetSavedDialogsByIDTypeID, savedDialogsWithTopic())

	topics, err := c.GetDirectMessagesTopicsByID(t.Context(), testForumChat, []int64{55})
	if err != nil {
		t.Fatalf("GetDirectMessagesTopicsByID: %v", err)
	}
	if len(topics) != 1 || topics[0].PeerID != 55 {
		t.Fatalf("topics = %+v", topics)
	}
	req, ok := inv.lastCall().(*tg.MessagesGetSavedDialogsByIDRequest)
	if !ok || len(req.Ids) != 1 {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	if id, ok := req.Ids[0].(*tg.InputPeerUser); !ok || id.UserID != 55 {
		t.Fatalf("ids = %#v", req.Ids)
	}
}
