package telegram

import (
	"testing"

	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/tg"
	"github.com/mtgo-labs/mtgo/tgerr"
)

func TestUserCheckUsername(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})

	free, err := c.CheckUsername(t.Context(), 0, "ann")
	if err != nil || !free {
		t.Fatalf("CheckUsername = %v, %v", free, err)
	}
	if req, ok := inv.lastCall().(*tg.AccountCheckUsernameRequest); !ok || req.Username != "ann" {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	if free, err = c.CheckUsername(t.Context(), testForumChat, "news"); err != nil || !free {
		t.Fatalf("CheckUsername = %v, %v", free, err)
	}
	req, ok := inv.lastCall().(*tg.ChannelsCheckUsernameRequest)
	if !ok || req.Username != "news" || req.Channel == nil {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	c.testInvoker = &failingInvoker{Invoker: inv, errs: map[uint32]error{
		tg.AccountCheckUsernameTypeID: tgerr.New(400, "USERNAME_OCCUPIED"),
	}}
	if free, err = c.CheckUsername(t.Context(), 0, "durov"); err != nil || free {
		t.Fatalf("CheckUsername = %v, %v", free, err)
	}
}

func TestGetSavedMusic(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	inv.setResult(tg.UsersGetSavedMusicTypeID, &tg.UsersSavedMusic{
		Count:     12,
		Documents: []tg.DocumentClass{&tg.Document{ID: 5}, &tg.Document{ID: 6}},
	})

	tracks, count, err := c.GetSavedMusic(t.Context(), 10, 2, 2)
	if err != nil || len(tracks) != 2 || count != 12 {
		t.Fatalf("GetSavedMusic = %d tracks, count %d, %v", len(tracks), count, err)
	}
	req, ok := inv.lastCall().(*tg.UsersGetSavedMusicRequest)
	if !ok || req.Offset != 2 || req.Limit != 2 {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	count, err = c.GetSavedMusicCount(t.Context(), 10)
	if err != nil || count != 12 {
		t.Fatalf("GetSavedMusicCount = %d, %v", count, err)
	}
	req, ok = inv.lastCall().(*tg.UsersGetSavedMusicRequest)
	if !ok || req.Limit != 1 {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestGetDefaultEmojiStatuses(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResult(tg.AccountGetDefaultEmojiStatusesTypeID, &tg.AccountEmojiStatuses{
		Statuses: []tg.EmojiStatusClass{&tg.EmojiStatus{DocumentID: 5}},
	})

	statuses, err := c.GetDefaultEmojiStatuses(t.Context())
	if err != nil || len(statuses) != 1 {
		t.Fatalf("GetDefaultEmojiStatuses = %+v, %v", statuses, err)
	}

	inv.setResult(tg.AccountGetDefaultEmojiStatusesTypeID, &tg.AccountEmojiStatusesNotModified{})
	if statuses, err = c.GetDefaultEmojiStatuses(t.Context()); err != nil || statuses != nil {
		t.Fatalf("not modified = %+v, %v", statuses, err)
	}
}

func TestSetPersonalChannel(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})

	if err := c.SetPersonalChannel(t.Context(), testForumChat); err != nil {
		t.Fatalf("SetPersonalChannel: %v", err)
	}
	req, ok := inv.lastCall().(*tg.AccountUpdatePersonalChannelRequest)
	if !ok || req.Channel == nil {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	if err := c.SetPersonalChannel(t.Context(), 0); err != nil {
		t.Fatalf("SetPersonalChannel: %v", err)
	}
	req, ok = inv.lastCall().(*tg.AccountUpdatePersonalChannelRequest)
	if !ok {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	if _, empty := req.Channel.(*tg.InputChannelEmpty); !empty {
		t.Fatalf("channel = %#v", req.Channel)
	}
}

func TestGetProfilePhotosCount(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})
	inv.setResult(tg.PhotosGetUserPhotosTypeID, &tg.PhotosPhotosSlice{Count: 4})
	inv.setResult(tg.MessagesGetSearchCountersTypeID, &tg.GenericVector{Items: []tg.TLObject{
		&tg.MessagesDialogsSlice{Count: 3},
	}})

	count, err := c.GetProfilePhotosCount(t.Context(), 10)
	if err != nil || count != 4 {
		t.Fatalf("GetProfilePhotosCount = %d, %v", count, err)
	}
	req, ok := inv.lastCall().(*tg.PhotosGetUserPhotosRequest)
	if !ok || req.Limit != 1 {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	count, err = c.GetProfilePhotosCount(t.Context(), testForumChat)
	if err != nil || count != 3 {
		t.Fatalf("GetProfilePhotosCount = %d, %v", count, err)
	}
	counters, ok := inv.lastCall().(*tg.MessagesGetSearchCountersRequest)
	if !ok || len(counters.Filters) != 1 {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestProfileColors(t *testing.T) {
	c, inv := newClientWithMock(t)

	if err := c.SetProfileAccentColor(t.Context(), 2, 0); err != nil {
		t.Fatalf("SetProfileAccentColor: %v", err)
	}
	req, ok := inv.lastCall().(*tg.AccountUpdateColorRequest)
	if !ok || !req.ForProfile {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	if color, ok := req.Color.(*tg.PeerColor); !ok || color.Color != 2 {
		t.Fatalf("color = %#v", req.Color)
	}

	if err := c.SetProfileAccentColor(t.Context(), 0, 0); err != nil {
		t.Fatalf("SetProfileAccentColor: %v", err)
	}
	req, ok = inv.lastCall().(*tg.AccountUpdateColorRequest)
	if !ok || req.Color != nil {
		t.Fatalf("clear request = %#v", inv.lastCall())
	}

	if err := c.SetUpgradedGiftColors(t.Context(), 77); err != nil {
		t.Fatalf("SetUpgradedGiftColors: %v", err)
	}
	req, ok = inv.lastCall().(*tg.AccountUpdateColorRequest)
	if !ok {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	if collectible, ok := req.Color.(*tg.InputPeerColorCollectible); !ok || collectible.CollectibleID != 77 {
		t.Fatalf("color = %#v", req.Color)
	}
}

func TestSetInactiveSessionTTL(t *testing.T) {
	c, inv := newClientWithMock(t)

	if err := c.SetInactiveSessionTTL(t.Context(), 365); err != nil {
		t.Fatalf("SetInactiveSessionTTL: %v", err)
	}
	req, ok := inv.lastCall().(*tg.AccountSetAuthorizationTTLRequest)
	if !ok || req.AuthorizationTTLDays != 365 {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestProfileAudio(t *testing.T) {
	c, inv := newClientWithMock(t)

	if err := c.AddProfileAudio(t.Context(), FromIDs(500, 600, []byte{1, 2}), &params.SendAudio{Title: "Song"}); err != nil {
		t.Fatalf("AddProfileAudio: %v", err)
	}
	req, ok := inv.lastCall().(*tg.AccountSaveMusicRequest)
	if !ok || req.Unsave || req.AfterID != nil {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	if document, ok := req.ID.(*tg.InputDocument); !ok || document.ID != 500 {
		t.Fatalf("document = %#v", req.ID)
	}
	if err := c.AddProfileAudio(t.Context(), nil); err == nil {
		t.Fatal("AddProfileAudio accepted no file")
	}

	first := &tg.InputDocument{ID: 500, AccessHash: 600, FileReference: []byte{1}}
	second := &tg.InputDocument{ID: 501, AccessHash: 601, FileReference: []byte{2}}
	if err := c.RemoveProfileAudio(t.Context(), first); err != nil {
		t.Fatalf("RemoveProfileAudio: %v", err)
	}
	req, ok = inv.lastCall().(*tg.AccountSaveMusicRequest)
	if !ok || !req.Unsave {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	if err := c.SetProfileAudioPosition(t.Context(), second, first); err != nil {
		t.Fatalf("SetProfileAudioPosition: %v", err)
	}
	req, ok = inv.lastCall().(*tg.AccountSaveMusicRequest)
	if !ok || req.Unsave || req.AfterID != tg.InputDocumentClass(first) || req.ID != tg.InputDocumentClass(second) {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	if err := c.SetProfileAudioPosition(t.Context(), second, nil); err != nil {
		t.Fatalf("SetProfileAudioPosition: %v", err)
	}
	req, ok = inv.lastCall().(*tg.AccountSaveMusicRequest)
	if !ok || req.AfterID != nil {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}
