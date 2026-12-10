package telegram

import (
	"testing"
	"time"

	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

var testWebView = params.WebView{StartParam: "start", Platform: "android", Compact: true, Fullscreen: true}

func TestSuggestedPostApproval(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	schedule := int32(1700000000)

	if err := c.ApproveSuggestedPost(t.Context(), 10, 77, &schedule); err != nil {
		t.Fatalf("ApproveSuggestedPost: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesToggleSuggestedPostApprovalRequest)
	if !ok || req.Reject || req.MsgID != 77 || req.ScheduleDate != schedule {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	if err := c.DeclineSuggestedPost(t.Context(), 10, 77, "Not relevant"); err != nil {
		t.Fatalf("DeclineSuggestedPost: %v", err)
	}
	req, ok = inv.lastCall().(*tg.MessagesToggleSuggestedPostApprovalRequest)
	if !ok || !req.Reject || req.RejectComment != "Not relevant" || req.ScheduleDate != 0 {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestGetAvailableEffects(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResult(tg.MessagesGetAvailableEffectsTypeID, &tg.MessagesAvailableEffects{
		Effects: []*tg.AvailableEffect{
			{ID: 1, Emoticon: "🔥", EffectStickerID: 5},
			{ID: 2, Emoticon: "🎉", EffectStickerID: 6, PremiumRequired: true},
		},
	})

	effects, err := c.GetAvailableEffects(t.Context())
	if err != nil {
		t.Fatalf("GetAvailableEffects: %v", err)
	}
	if len(effects) != 2 || effects[0].Emoji != "🔥" || effects[0].IsPremium || !effects[1].IsPremium {
		t.Fatalf("effects = %+v", effects)
	}

	inv.setResult(tg.MessagesGetAvailableEffectsTypeID, &tg.MessagesAvailableEffectsNotModified{})
	if effects, err = c.GetAvailableEffects(t.Context()); err != nil || effects != nil {
		t.Fatalf("not modified = %+v, %v", effects, err)
	}
}

func TestComposeTextWithAIAndFixText(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResult(tg.MessagesComposeMessageWithAiTypeID, &tg.MessagesComposedMessageWithAi{
		ResultText: &tg.TextWithEntities{Text: "Hola"},
	})
	addEmojis := true

	result, err := c.ComposeTextWithAI(t.Context(), &tg.TextWithEntities{Text: "Hello"}, "es", "poetic", &addEmojis)
	if err != nil {
		t.Fatalf("ComposeTextWithAI: %v", err)
	}
	if result == nil || result.Text != "Hola" {
		t.Fatalf("result = %+v", result)
	}
	req, ok := inv.lastCall().(*tg.MessagesComposeMessageWithAiRequest)
	if !ok || req.Proofread || !req.Emojify || req.TranslateToLang != "es" || req.Tone == nil {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	if tone, ok := req.Tone.(*tg.InputAiComposeToneDefault); !ok || tone.Tone != "poetic" {
		t.Fatalf("tone = %#v", req.Tone)
	}

	if _, err := c.FixTextWithAI(t.Context(), &tg.TextWithEntities{Text: "Helo"}); err != nil {
		t.Fatalf("FixTextWithAI: %v", err)
	}
	req, ok = inv.lastCall().(*tg.MessagesComposeMessageWithAiRequest)
	if !ok || !req.Proofread || req.Emojify || req.Tone != nil {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	if _, err := c.ComposeTextWithAI(t.Context(), nil, "", "", nil); err == nil {
		t.Fatal("ComposeTextWithAI accepted nil text")
	}
}

func TestPollOptions(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})

	if err := c.AddPollOption(t.Context(), 10, 77, &types.InputPollOption{Text: "Maybe"}); err != nil {
		t.Fatalf("AddPollOption: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesAddPollAnswerRequest)
	if !ok || req.MsgID != 77 || req.Answer == nil {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	if answer, ok := req.Answer.(*tg.InputPollAnswer); !ok || answer.Text.Text != "Maybe" {
		t.Fatalf("answer = %#v", req.Answer)
	}

	if err := c.DeletePollOption(t.Context(), 10, 77, "Maybe"); err != nil {
		t.Fatalf("DeletePollOption: %v", err)
	}
	del, ok := inv.lastCall().(*tg.MessagesDeletePollAnswerRequest)
	if !ok || string(del.Option) != "Maybe" {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestGetUserPersonalChatMessages(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	inv.setResult(tg.MessagesGetPersonalChannelHistoryTypeID, &tg.MessagesMessages{
		Messages: []tg.MessageClass{&tg.Message{ID: 5, PeerID: &tg.PeerChannel{ChannelID: 300}, Message: "post"}},
		Chats:    []tg.ChatClass{&tg.Channel{ID: 300, Title: "Posts"}},
	})

	messages, err := c.GetUserPersonalChatMessages(t.Context(), 10, 20, 40, 100)
	if err != nil {
		t.Fatalf("GetUserPersonalChatMessages: %v", err)
	}
	if len(messages) != 1 || messages[0].ID != 5 || messages[0].Text != "post" {
		t.Fatalf("messages = %+v", messages)
	}
	req, ok := inv.lastCall().(*tg.MessagesGetPersonalChannelHistoryRequest)
	// The ID bounds are inclusive for the caller and exclusive on the wire.
	if !ok || req.Limit != 20 || req.MaxID != 101 || req.MinID != 39 {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestGetUserPersonalChatMessages_Limit(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	inv.setResult(tg.MessagesGetPersonalChannelHistoryTypeID, &tg.MessagesMessages{
		Messages: []tg.MessageClass{&tg.Message{ID: 5, PeerID: &tg.PeerChannel{ChannelID: 300}, Message: "post"}},
		Chats:    []tg.ChatClass{&tg.Channel{ID: 300, Title: "Posts"}},
	})

	// The listing is a single page of at most 20 posts, whatever the limit.
	for limit, want := range map[int]int32{0: 20, 1: 1, 20: 20, 500: 20} {
		messages, err := c.GetUserPersonalChatMessages(t.Context(), 10, limit, 0, 0)
		if err != nil {
			t.Fatalf("GetUserPersonalChatMessages(limit %d): %v", limit, err)
		}
		req, ok := inv.lastCall().(*tg.MessagesGetPersonalChannelHistoryRequest)
		if !ok || req.Limit != want {
			t.Errorf("limit %d: request = %#v, want a page of %d", limit, inv.lastCall(), want)
		}
		if len(messages) != 1 {
			t.Errorf("limit %d: messages = %+v, want the single post", limit, messages)
		}
	}
	if inv.callCount() != 4 {
		t.Errorf("RPC calls = %d, want one per limit", inv.callCount())
	}
}

func TestGetDirectMessagesChatTopicHistory(t *testing.T) {
	c, inv := newClientWithQueue(t,
		&tg.MessagesMessages{Messages: []tg.MessageClass{
			&tg.Message{ID: 9, PeerID: &tg.PeerUser{UserID: 55}, Message: "new"},
			&tg.Message{ID: 7, PeerID: &tg.PeerUser{UserID: 55}, Message: "old"},
		}},
		&tg.MessagesMessages{},
		&tg.MessagesMessages{Messages: []tg.MessageClass{
			&tg.Message{ID: 9, PeerID: &tg.PeerUser{UserID: 55}, Message: "new"},
			&tg.Message{ID: 7, PeerID: &tg.PeerUser{UserID: 55}, Message: "old"},
		}},
		&tg.MessagesMessages{},
	)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})
	c.CachePeer(55, &tg.InputPeerUser{UserID: 55, AccessHash: 9})

	messages, err := c.GetDirectMessagesChatTopicHistory(t.Context(), testForumChat, 55, 0, 0, 0, 0, 0, 0, false)
	if err != nil {
		t.Fatalf("GetDirectMessagesChatTopicHistory: %v", err)
	}
	if len(messages) != 2 || messages[0].ID != 9 {
		t.Fatalf("messages = %+v", messages)
	}
	// A zero limit reads the whole history: the empty second page ends it.
	if inv.callCount() != 2 {
		t.Fatalf("RPC calls = %d, want 2", inv.callCount())
	}
	req, ok := inv.callAt(t, 0).(*tg.MessagesGetSavedHistoryRequest)
	if !ok || req.Limit != 100 || req.AddOffset != 0 || req.OffsetID != 0 {
		t.Fatalf("request = %#v", inv.callAt(t, 0))
	}
	if parent, ok := req.ParentPeer.(*tg.InputPeerChannel); !ok || parent.ChannelID != 200 {
		t.Fatalf("parent = %#v", req.ParentPeer)
	}
	next, ok := inv.callAt(t, 1).(*tg.MessagesGetSavedHistoryRequest)
	if !ok || next.OffsetID != 7 || next.AddOffset != 0 {
		t.Fatalf("second request = %#v, want it to continue after message 7", inv.callAt(t, 1))
	}

	messages, err = c.GetDirectMessagesChatTopicHistory(t.Context(), testForumChat, 55, 50, 2, 9, 0, 0, 0, true)
	if err != nil {
		t.Fatalf("GetDirectMessagesChatTopicHistory reverse: %v", err)
	}
	if len(messages) != 2 || messages[0].ID != 7 {
		t.Fatalf("reversed messages = %+v", messages)
	}
	req, ok = inv.callAt(t, 2).(*tg.MessagesGetSavedHistoryRequest)
	if !ok || req.AddOffset != -52 || req.OffsetID != 9 {
		t.Fatalf("reverse request = %#v", inv.callAt(t, 2))
	}
	// Read oldest first, the next page starts right after the newest message.
	next, ok = inv.callAt(t, 3).(*tg.MessagesGetSavedHistoryRequest)
	if !ok || next.OffsetID != 10 || next.AddOffset != -52 {
		t.Fatalf("second reverse request = %#v, want it to continue after message 9", inv.callAt(t, 3))
	}
}

func TestDeleteDirectMessagesChatTopicHistory(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})
	c.CachePeer(55, &tg.InputPeerUser{UserID: 55, AccessHash: 9})
	inv.setResult(tg.MessagesDeleteSavedHistoryTypeID, &tg.MessagesAffectedHistory{PTSCount: 3})
	minDate := time.Unix(1700000000, 0)

	deleted, err := c.DeleteDirectMessagesChatTopicHistory(t.Context(), testForumChat, 55, 100, &minDate, nil)
	if err != nil || deleted != 3 {
		t.Fatalf("DeleteDirectMessagesChatTopicHistory = %d, %v", deleted, err)
	}
	req, ok := inv.lastCall().(*tg.MessagesDeleteSavedHistoryRequest)
	if !ok || req.MaxID != 100 || req.MinDate != 1700000000 || req.MaxDate != 0 {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestSetDirectMessagesChatTopicIsMarkedAsUnread(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})
	c.CachePeer(55, &tg.InputPeerUser{UserID: 55, AccessHash: 9})

	if err := c.SetDirectMessagesChatTopicIsMarkedAsUnread(t.Context(), testForumChat, 55, true); err != nil {
		t.Fatalf("SetDirectMessagesChatTopicIsMarkedAsUnread: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesMarkDialogUnreadRequest)
	if !ok || !req.Unread {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	dialog, ok := req.Peer.(*tg.InputDialogPeer)
	if !ok {
		t.Fatalf("peer = %#v", req.Peer)
	}
	if user, ok := dialog.Peer.(*tg.InputPeerUser); !ok || user.UserID != 55 {
		t.Fatalf("peer = %#v", dialog.Peer)
	}
}

func TestWebAppURLs(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	c.CachePeer(99, &tg.InputPeerUser{UserID: 99, AccessHash: 30})
	inv.setResult(tg.MessagesRequestMainWebViewTypeID, &tg.WebViewResultURL{URL: "https://app/main"})
	inv.setResult(tg.MessagesRequestAppWebViewTypeID, &tg.WebViewResultURL{URL: "https://app/short"})
	inv.setResult(tg.MessagesRequestSimpleWebViewTypeID, &tg.WebViewResultURL{URL: "https://app/menu"})
	inv.setResult(tg.MessagesRequestWebViewTypeID, &tg.WebViewResultURL{URL: "https://app/open"})

	url, err := c.GetMainWebApp(t.Context(), 10, 99, &testWebView)
	if err != nil || url != "https://app/main" {
		t.Fatalf("GetMainWebApp = %q, %v", url, err)
	}
	req, ok := inv.lastCall().(*tg.MessagesRequestMainWebViewRequest)
	if !ok || req.Platform != "android" || req.StartParam != "start" || !req.Compact {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	url, err = c.GetWebAppLinkURL(t.Context(), 10, 99, "shop", true, &testWebView)
	if err != nil || url != "https://app/short" {
		t.Fatalf("GetWebAppLinkURL = %q, %v", url, err)
	}
	appReq, ok := inv.lastCall().(*tg.MessagesRequestAppWebViewRequest)
	if !ok || !appReq.WriteAllowed {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	app, ok := appReq.App.(*tg.InputBotAppShortName)
	if !ok || app.ShortName != "shop" {
		t.Fatalf("app = %#v", appReq.App)
	}

	url, err = c.GetWebAppURL(t.Context(), 99, "", &testWebView)
	if err != nil || url != "https://app/menu" {
		t.Fatalf("GetWebAppURL = %q, %v", url, err)
	}
	simple, ok := inv.lastCall().(*tg.MessagesRequestSimpleWebViewRequest)
	if !ok || !simple.FromSideMenu || simple.URL != "" {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	url, err = c.OpenWebApp(t.Context(), 10, 99, "https://app/start", &testWebView)
	if err != nil || url != "https://app/open" {
		t.Fatalf("OpenWebApp = %q, %v", url, err)
	}
	open, ok := inv.lastCall().(*tg.MessagesRequestWebViewRequest)
	if !ok || open.FromBotMenu || open.URL != "https://app/start" || !open.Fullscreen {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	if _, err = c.OpenWebApp(t.Context(), 10, 99, ""); err != nil {
		t.Fatalf("OpenWebApp: %v", err)
	}
	open, ok = inv.lastCall().(*tg.MessagesRequestWebViewRequest)
	if !ok || !open.FromBotMenu || open.Platform == "" {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}
