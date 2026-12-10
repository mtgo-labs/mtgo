package telegram

import (
	"context"
	"testing"

	"github.com/mtgo-labs/mtgo/tg"
)

func TestPinChatStories_ProfileByDefault(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})
	inv.setResult(tg.StoriesTogglePinnedToTopTypeID, &tg.BoolTrue{})

	if err := c.PinChatStories(context.Background(), 10, []int32{5, 6}); err != nil {
		t.Fatalf("PinChatStories() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.StoriesTogglePinnedToTopRequest)
	if !ok || len(req.ID) != 2 || req.ID[1] != 6 || req.Peer == nil {
		t.Errorf("request = %#v (%T), want two stories pinned to the profile", req, inv.lastCall())
	}
}

func TestPinChatStories_InList(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})
	inv.setResult(tg.StoriesTogglePinnedTypeID, &tg.BoolTrue{})

	if err := c.PinChatStories(context.Background(), 10, []int32{5}, &PinChatStoriesOption{InList: true}); err != nil {
		t.Fatalf("PinChatStories(InList) error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.StoriesTogglePinnedRequest)
	if !ok || !req.Pinned || len(req.ID) != 1 || req.ID[0] != 5 {
		t.Errorf("request = %#v (%T), want story 5 pinned in the stories list", req, inv.lastCall())
	}
}

func TestUnpinChatStories(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})
	inv.setResult(tg.StoriesTogglePinnedTypeID, &tg.BoolTrue{})

	if err := c.UnpinChatStories(context.Background(), 10, []int32{5}); err != nil {
		t.Fatalf("UnpinChatStories() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.StoriesTogglePinnedRequest)
	if !ok || req.Pinned || len(req.ID) != 1 || req.ID[0] != 5 {
		t.Errorf("request = %#v (%T), want story 5 unpinned", req, inv.lastCall())
	}
}
