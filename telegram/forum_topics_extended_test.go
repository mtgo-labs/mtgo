package telegram

import (
	"testing"

	"github.com/mtgo-labs/mtgo/tg"
)

const testForumChat int64 = -1_000_000_000_200

func TestToggleForumTopics(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})

	if err := c.ToggleForumTopics(t.Context(), testForumChat, true, true, false); err != nil {
		t.Fatalf("ToggleForumTopics: %v", err)
	}
	req, ok := inv.lastCall().(*tg.ChannelsToggleForumRequest)
	if !ok || !req.Enabled || !req.Tabs || req.Sidebar {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	channel, ok := req.Channel.(*tg.InputChannel)
	if !ok || channel.ChannelID != 200 || channel.AccessHash != 7 {
		t.Fatalf("channel = %#v", req.Channel)
	}
}

func TestPinAndUnpinForumTopic(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})

	if err := c.PinForumTopic(t.Context(), testForumChat, 5); err != nil {
		t.Fatalf("PinForumTopic: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesUpdatePinnedForumTopicRequest)
	if !ok || !req.Pinned || req.TopicID != 5 {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	if err := c.UnpinForumTopic(t.Context(), testForumChat, 5); err != nil {
		t.Fatalf("UnpinForumTopic: %v", err)
	}
	req, ok = inv.lastCall().(*tg.MessagesUpdatePinnedForumTopicRequest)
	if !ok || req.Pinned || req.TopicID != 5 {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestUnpinAllGeneralForumTopicMessages(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})

	inv.setResult(tg.MessagesUnpinAllMessagesTypeID, &tg.MessagesAffectedHistory{})
	if err := c.UnpinAllGeneralForumTopicMessages(t.Context(), testForumChat); err != nil {
		t.Fatalf("UnpinAllGeneralForumTopicMessages: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesUnpinAllMessagesRequest)
	if !ok || req.TopMsgID != generalForumTopicID {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestHideAndUnhideGeneralForumTopic(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})

	if err := c.HideGeneralForumTopic(t.Context(), testForumChat); err != nil {
		t.Fatalf("HideGeneralForumTopic: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesEditForumTopicRequest)
	if !ok || !req.Hidden || req.TopicID != generalForumTopicID {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	if err := c.UnhideGeneralForumTopic(t.Context(), testForumChat); err != nil {
		t.Fatalf("UnhideGeneralForumTopic: %v", err)
	}
	req, ok = inv.lastCall().(*tg.MessagesEditForumTopicRequest)
	if !ok || req.Hidden || !req.Flags.Has(3) {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestGetForumTopicsByID(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})
	inv.setResult(tg.MessagesGetForumTopicsByIDTypeID, &tg.MessagesForumTopics{
		Topics: []tg.ForumTopicClass{&tg.ForumTopic{ID: 5, Title: "News"}},
	})

	topics, err := c.GetForumTopicsByID(t.Context(), testForumChat, []int32{5, 9})
	if err != nil {
		t.Fatalf("GetForumTopicsByID: %v", err)
	}
	if len(topics) != 1 || topics[0].ID != 5 || topics[0].Title != "News" {
		t.Fatalf("topics = %+v", topics)
	}
	req, ok := inv.lastCall().(*tg.MessagesGetForumTopicsByIDRequest)
	if !ok || len(req.Topics) != 2 {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}
