package telegram

import (
	"context"
	"testing"

	"github.com/mtgo-labs/mtgo/tg"
)

func TestReorderChatUsernames(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(100, &tg.InputPeerChannel{ChannelID: 100, AccessHash: 20})
	inv.setResult(tg.ChannelsReorderUsernamesTypeID, &tg.BoolTrue{})

	if err := c.ReorderChatUsernames(context.Background(), 100, []string{"alpha", "beta"}); err != nil {
		t.Fatalf("ReorderChatUsernames() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.ChannelsReorderUsernamesRequest)
	if !ok || req.Channel == nil || len(req.Order) != 2 || req.Order[0] != "alpha" {
		t.Errorf("request = %#v (%T), want the usernames of channel 100 reordered", req, inv.lastCall())
	}
}

func TestSetChatAccentColor_Self(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResult(tg.AccountUpdateColorTypeID, &tg.BoolTrue{})

	if err := c.SetChatAccentColor(context.Background(), 0, 4, 55, false); err != nil {
		t.Fatalf("SetChatAccentColor(self) error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.AccountUpdateColorRequest)
	if !ok {
		t.Fatalf("expected AccountUpdateColorRequest, got %T", inv.lastCall())
	}
	// forProfile false colors the name in message bubbles instead of the profile.
	if req.ForProfile {
		t.Errorf("request = %#v, want the bubble color", req)
	}
	color, ok := req.Color.(*tg.PeerColor)
	if !ok || color.Color != 4 || color.BackgroundEmojiID != 55 {
		t.Errorf("color = %#v, want palette 4 with background emoji 55", req.Color)
	}

	// Both values zero clear the custom color.
	if err := c.SetChatAccentColor(context.Background(), 0, 0, 0, true); err != nil {
		t.Fatalf("SetChatAccentColor(clear) error: %v", err)
	}
	req, ok = inv.lastCall().(*tg.AccountUpdateColorRequest)
	if !ok || req.Color != nil || !req.ForProfile {
		t.Errorf("request = %#v, want the profile color cleared", req)
	}
}

func TestSetChatAccentColor_Channel(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(100, &tg.InputPeerChannel{ChannelID: 100, AccessHash: 20})
	inv.setResult(tg.ChannelsUpdateColorTypeID, &tg.Updates{})

	if err := c.SetChatAccentColor(context.Background(), 100, 4, 55, true); err != nil {
		t.Fatalf("SetChatAccentColor() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.ChannelsUpdateColorRequest)
	if !ok || req.Color != 4 || req.BackgroundEmojiID != 55 || !req.ForProfile || req.Channel == nil {
		t.Errorf("request = %#v (%T), want the channel's profile color", req, inv.lastCall())
	}
}
