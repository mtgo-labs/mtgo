package telegram

import (
	"context"
	"testing"

	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/tg"
)

func storyCopyUpdates() *tg.Updates {
	return &tg.Updates{
		Updates: []tg.UpdateClass{&tg.UpdateStory{
			Peer:  &tg.PeerUser{UserID: 5},
			Story: &tg.StoryItem{ID: 9, Date: 1700000000, ExpireDate: 1700003600},
		}},
		Users: []tg.UserClass{&tg.User{ID: 5, AccessHash: 7, FirstName: "Poster"}},
		Chats: []tg.ChatClass{},
	}
}

func TestCopyStory(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	c.CachePeer(20, &tg.InputPeerChannel{ChannelID: 20, AccessHash: 30})
	inv.setResult(tg.StoriesSendStoryTypeID, storyCopyUpdates())

	story, err := c.CopyStory(context.Background(), 10, 20, 123)
	if err != nil {
		t.Fatalf("CopyStory() error: %v", err)
	}
	if story == nil || story.ID != 9 {
		t.Fatalf("story = %#v, want the copied story 9", story)
	}
	req, ok := inv.lastCall().(*tg.StoriesSendStoryRequest)
	if !ok {
		t.Fatalf("expected StoriesSendStoryRequest, got %T", inv.lastCall())
	}
	media, ok := req.Media.(*tg.InputMediaStory)
	if !ok {
		t.Fatalf("media = %T, want InputMediaStory", req.Media)
	}
	source, ok := media.Peer.(*tg.InputPeerChannel)
	if !ok || source.ChannelID != 20 || media.ID != 123 {
		t.Errorf("media = %#v, want story 123 of channel 20", media)
	}
	target, ok := req.Peer.(*tg.InputPeerUser)
	if !ok || target.UserID != 10 {
		t.Errorf("peer = %#v, want user 10 posting the copy", req.Peer)
	}
	// Without options the copy keeps the caption, lifetime, and defaults.
	if req.Flags.Has(0) || req.Flags.Has(1) || req.Flags.Has(3) || req.Flags.Has(4) {
		t.Errorf("flags = %b, want no caption, entities, period, or protection", req.Flags)
	}
}

func TestCopyStory_Options(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	c.CachePeer(20, &tg.InputPeerChannel{ChannelID: 20, AccessHash: 30})
	inv.setResult(tg.StoriesSendStoryTypeID, storyCopyUpdates())

	caption := "<b>Mine now</b>"
	period := int32(43200)
	privacy := []tg.InputPrivacyRuleClass{&tg.InputPrivacyValueAllowAll{}}
	if _, err := c.CopyStory(context.Background(), 10, 20, 123, &CopyStoryOption{
		Caption:      &caption,
		ParseMode:    params.ParseModeHTML,
		Period:       &period,
		PrivacyRules: privacy,
		NoForwards:   true,
	}); err != nil {
		t.Fatalf("CopyStory() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.StoriesSendStoryRequest)
	if !ok {
		t.Fatalf("expected StoriesSendStoryRequest, got %T", inv.lastCall())
	}
	if req.Caption != "Mine now" || len(req.Entities) != 1 {
		t.Errorf("caption = %q with %d entities, want the parsed new caption", req.Caption, len(req.Entities))
	}
	if req.Period != 43200 || !req.Noforwards || len(req.PrivacyRules) != 1 {
		t.Errorf("request = %#v, want a 12-hour protected copy with explicit privacy", req)
	}
	for _, bit := range []int{0, 1, 3, 4} {
		if !req.Flags.Has(bit) {
			t.Errorf("flag %d not set in %b", bit, req.Flags)
		}
	}
}

func TestCopyStory_RemoveCaption(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	c.CachePeer(20, &tg.InputPeerChannel{ChannelID: 20, AccessHash: 30})
	inv.setResult(tg.StoriesSendStoryTypeID, storyCopyUpdates())

	empty := ""
	if _, err := c.CopyStory(context.Background(), 10, 20, 123, &CopyStoryOption{Caption: &empty}); err != nil {
		t.Fatalf("CopyStory() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.StoriesSendStoryRequest)
	if !ok {
		t.Fatalf("expected StoriesSendStoryRequest, got %T", inv.lastCall())
	}
	// Removing the caption is an explicit empty caption, not an omitted one.
	if req.Caption != "" || !req.Flags.Has(0) || req.Flags.Has(1) {
		t.Errorf("caption = %q flags = %b, want the caption flag set with no entities", req.Caption, req.Flags)
	}
}
