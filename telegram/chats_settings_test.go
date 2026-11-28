package telegram

import (
	"testing"

	"github.com/mtgo-labs/mtgo/tg"
)

func TestGetChatSettings(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	inv.setResult(tg.MessagesGetPeerSettingsTypeID, &tg.MessagesPeerSettings{
		Settings: &tg.PeerSettings{ReportSpam: true, ChargePaidMessageStars: 5},
		Users:    []tg.UserClass{&tg.User{ID: 10, FirstName: "Ann"}},
	})

	settings, err := c.GetChatSettings(t.Context(), 10)
	if err != nil {
		t.Fatalf("GetChatSettings: %v", err)
	}
	if settings == nil || !settings.CanReportSpam || settings.ChargePaidMessageStars != 5 {
		t.Fatalf("settings = %+v", settings)
	}
	req, ok := inv.lastCall().(*tg.MessagesGetPeerSettingsRequest)
	if !ok || req.Peer == nil {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestGetPersonalChannels(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResult(tg.ChannelsGetAdminedPublicChannelsTypeID, &tg.MessagesChats{
		Chats: []tg.ChatClass{&tg.Channel{ID: 5, Title: "News"}},
	})

	chats, err := c.GetPersonalChannels(t.Context())
	if err != nil {
		t.Fatalf("GetPersonalChannels: %v", err)
	}
	if len(chats) != 1 || chats[0].ID != -1_000_000_000_005 {
		t.Fatalf("chats = %+v", chats)
	}
	req, ok := inv.lastCall().(*tg.ChannelsGetAdminedPublicChannelsRequest)
	if !ok || !req.ForPersonal {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestGetDialogsCount(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResult(tg.MessagesGetDialogsTypeID, &tg.MessagesDialogsSlice{Count: 42})
	archive := true

	count, err := c.GetDialogsCount(t.Context(), false, &archive)
	if err != nil || count != 42 {
		t.Fatalf("GetDialogsCount = %d, %v", count, err)
	}
	req, ok := inv.lastCall().(*tg.MessagesGetDialogsRequest)
	if !ok || req.Limit != 1 || req.FolderID != 1 {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	mainList := false
	if _, err := c.GetDialogsCount(t.Context(), false, &mainList); err != nil {
		t.Fatalf("GetDialogsCount: %v", err)
	}
	req, ok = inv.lastCall().(*tg.MessagesGetDialogsRequest)
	if !ok || req.FolderID != 0 || !req.Flags.Has(1) {
		t.Fatalf("main-list request = %#v", inv.lastCall())
	}

	if _, err := c.GetDialogsCount(t.Context(), false, nil); err != nil {
		t.Fatalf("GetDialogsCount: %v", err)
	}
	req, ok = inv.lastCall().(*tg.MessagesGetDialogsRequest)
	if !ok || req.Flags.Has(1) {
		t.Fatalf("all-dialogs request = %#v", inv.lastCall())
	}

	inv.setResult(tg.MessagesGetPinnedDialogsTypeID, &tg.MessagesPeerDialogs{
		Dialogs: []tg.DialogClass{&tg.Dialog{Peer: &tg.PeerUser{UserID: 1}}},
	})
	count, err = c.GetDialogsCount(t.Context(), true, nil)
	if err != nil || count != 1 {
		t.Fatalf("pinned GetDialogsCount = %d, %v", count, err)
	}
	pinned, ok := inv.lastCall().(*tg.MessagesGetPinnedDialogsRequest)
	if !ok || pinned.FolderID != 0 {
		t.Fatalf("pinned request = %#v", inv.lastCall())
	}
}

func TestSetChatDirectMessagesGroup(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})

	enabled := true
	if err := c.SetChatDirectMessagesGroup(t.Context(), testForumChat, 25, &enabled); err != nil {
		t.Fatalf("SetChatDirectMessagesGroup: %v", err)
	}
	req, ok := inv.lastCall().(*tg.ChannelsUpdatePaidMessagesPriceRequest)
	if !ok || req.SendPaidMessagesStars != 25 || !req.BroadcastMessagesAllowed {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	if err := c.SetChatDirectMessagesGroup(t.Context(), testForumChat, 0, nil); err != nil {
		t.Fatalf("SetChatDirectMessagesGroup: %v", err)
	}
	req, ok = inv.lastCall().(*tg.ChannelsUpdatePaidMessagesPriceRequest)
	if !ok || req.BroadcastMessagesAllowed {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestGetChatShareThemeBackdrops(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResult(tg.MessagesGetShareThemeBackdropsTypeID, &tg.ShareThemeBackdrops{
		Backdrops: []*tg.ShareThemeBackdropOption{{BackdropID: 1, Name: "Aurora"}},
	})

	backdrops, err := c.GetChatShareThemeBackdrops(t.Context())
	if err != nil {
		t.Fatalf("GetChatShareThemeBackdrops: %v", err)
	}
	if len(backdrops) != 1 || backdrops[0].Name != "Aurora" {
		t.Fatalf("backdrops = %+v", backdrops)
	}

	inv.setResult(tg.MessagesGetShareThemeBackdropsTypeID, &tg.ShareThemeBackdropsNotModified{})
	if backdrops, err = c.GetChatShareThemeBackdrops(t.Context()); err != nil || backdrops != nil {
		t.Fatalf("not modified = %+v, %v", backdrops, err)
	}
}

func TestToggleFolderTags(t *testing.T) {
	c, inv := newClientWithMock(t)

	if err := c.ToggleFolderTags(t.Context(), true); err != nil {
		t.Fatalf("ToggleFolderTags: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesToggleDialogFilterTagsRequest)
	if !ok || !req.Enabled {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestSetMainProfileTab(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})
	tab := &tg.ProfileTabPosts{}

	if err := c.SetMainProfileTab(t.Context(), 0, tab); err != nil {
		t.Fatalf("SetMainProfileTab: %v", err)
	}
	req, ok := inv.lastCall().(*tg.AccountSetMainProfileTabRequest)
	if !ok || req.Tab != tg.ProfileTabClass(tab) {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	if err := c.SetMainProfileTab(t.Context(), testForumChat, tab); err != nil {
		t.Fatalf("SetMainProfileTab: %v", err)
	}
	channelReq, ok := inv.lastCall().(*tg.ChannelsSetMainProfileTabRequest)
	if !ok || req.Tab == nil || channelReq.Tab != tg.ProfileTabClass(tab) {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	if channel, ok := channelReq.Channel.(*tg.InputChannel); !ok || channel.ChannelID != 200 {
		t.Fatalf("channel = %#v", channelReq.Channel)
	}
}
