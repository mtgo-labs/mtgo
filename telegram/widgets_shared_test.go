package telegram

import (
	"context"
	"testing"

	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/tg"
)

func TestSendMessage_LinkPreviewURL(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	if _, err := c.SendMessage(context.Background(), 10, "<b>Look</b>", &params.SendMessage{
		ParseMode:             params.ParseModeHTML,
		LinkPreviewURL:        "https://example.com/a",
		LinkPreferLargeMedia:  true,
		ShowCaptionAboveMedia: true,
		Silent:                true,
	}); err != nil {
		t.Fatalf("SendMessage() error: %v", err)
	}
	if inv.callCount() != 1 {
		t.Fatalf("RPC calls = %d, want 1", inv.callCount())
	}
	req, ok := inv.lastCall().(*tg.MessagesSendMediaRequest)
	if !ok {
		t.Fatalf("expected MessagesSendMediaRequest, got %T", inv.lastCall())
	}
	media, ok := req.Media.(*tg.InputMediaWebPage)
	if !ok {
		t.Fatalf("media = %T, want InputMediaWebPage", req.Media)
	}
	if media.URL != "https://example.com/a" || !media.ForceLargeMedia || media.ForceSmallMedia || !media.Optional {
		t.Errorf("media = %#v, want an optional large preview of the URL", media)
	}
	if req.Message != "Look" || len(req.Entities) != 1 {
		t.Errorf("message = %q with %d entities, want the parsed text with its bold entity", req.Message, len(req.Entities))
	}
	if !req.InvertMedia || !req.Silent {
		t.Errorf("request flags: invert %v silent %v, want the preview above the text, sent silently", req.InvertMedia, req.Silent)
	}
}

func TestSendMessage_DefaultLinkPreview(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	// Without a preview URL the text goes out as a plain text message.
	if _, err := c.SendMessage(context.Background(), 10, "see https://example.com"); err != nil {
		t.Fatalf("SendMessage() error: %v", err)
	}
	if _, ok := inv.lastCall().(*tg.MessagesSendMessageRequest); !ok {
		t.Fatalf("expected MessagesSendMessageRequest, got %T", inv.lastCall())
	}

	// ShowCaptionAboveMedia places the preview above the text.
	if _, err := c.SendMessage(context.Background(), 10, "see https://example.com", &params.SendMessage{
		ShowCaptionAboveMedia: true,
		LinkPreferSmallMedia:  true,
	}); err != nil {
		t.Fatalf("SendMessage(above) error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesSendMessageRequest)
	if !ok {
		t.Fatalf("expected MessagesSendMessageRequest, got %T", inv.lastCall())
	}
	if !req.InvertMedia || !req.Flags.Has(16) {
		t.Errorf("request = %#v, want the preview shown above the text", req)
	}
}

func TestSendSharedWidget(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	if _, err := c.SendSharedWidget(context.Background(), 10, 77, "per-chat", "caption"); err != nil {
		t.Fatalf("SendSharedWidget() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesSendMediaRequest)
	if !ok {
		t.Fatalf("expected MessagesSendMediaRequest, got %T", inv.lastCall())
	}
	media, ok := req.Media.(*tg.InputMediaWidgetID)
	if !ok {
		t.Fatalf("media = %T, want InputMediaWidgetID", req.Media)
	}
	if media.WidgetID != 77 || media.ChatData != "per-chat" || req.Message != "caption" {
		t.Errorf("request = %#v / %q, want widget 77 with per-chat data and the caption", media, req.Message)
	}
}

func TestEditInlineWidgetData(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResult(tg.MessagesEditInlineBotMessageWidgetDataTypeID, &tg.BoolTrue{})
	inlineID := &tg.InputBotInlineMessageID{DCID: 0, ID: 7, AccessHash: 99}

	if err := c.EditInlineWidgetData(context.Background(), inlineID, `{"v":2}`, "chat"); err != nil {
		t.Fatalf("EditInlineWidgetData() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesEditInlineBotMessageWidgetDataRequest)
	if !ok {
		t.Fatalf("expected MessagesEditInlineBotMessageWidgetDataRequest, got %T", inv.lastCall())
	}
	if req.ID != inlineID || req.PublicData != `{"v":2}` || req.ChatData != "chat" {
		t.Errorf("request = %#v, want both data fields for the inline message", req)
	}
}

func TestSetInlineGameScore(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(7, &tg.InputPeerUser{UserID: 7, AccessHash: 20})
	inv.setResult(tg.MessagesSetInlineGameScoreTypeID, &tg.BoolTrue{})
	inlineID := &tg.InputBotInlineMessageID{DCID: 0, ID: 7, AccessHash: 99}

	if err := c.SetInlineGameScore(context.Background(), inlineID, 7, 42, true, false); err != nil {
		t.Fatalf("SetInlineGameScore() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesSetInlineGameScoreRequest)
	if !ok {
		t.Fatalf("expected MessagesSetInlineGameScoreRequest, got %T", inv.lastCall())
	}
	user, ok := req.UserID.(*tg.InputUser)
	if !ok || user.UserID != 7 || req.Score != 42 || req.ID != inlineID {
		t.Errorf("request = %#v, want score 42 for user 7 on the inline message", req)
	}
	if !req.Force || req.EditMessage {
		t.Errorf("request flags: force %v edit %v, want forced without editing the message", req.Force, req.EditMessage)
	}
}

// TestInlineWidgetAndGameScoreRouteToInlineMessageDC verifies that operations
// on an inline message go to the DC embedded in its ID.
func TestInlineWidgetAndGameScoreRouteToInlineMessageDC(t *testing.T) {
	client, err := NewClient(1, "hash", nil)
	if err != nil {
		t.Fatal(err)
	}
	setDCPoolClientConnected(t, client, 2)
	client.CachePeer(7, &tg.InputPeerUser{UserID: 7, AccessHash: 20})

	dcInvoker := &capturingDCInvoker{}
	seedDCSession(t, client, 4, dcInvoker)
	inlineID := &tg.InputBotInlineMessageID64{DCID: 4, OwnerID: 7, ID: 7, AccessHash: 99}

	if err := client.EditInlineWidgetData(context.Background(), inlineID, "public", "chat"); err != nil {
		t.Fatalf("EditInlineWidgetData() error: %v", err)
	}
	if _, ok := dcInvoker.lastCall().(*tg.MessagesEditInlineBotMessageWidgetDataRequest); !ok {
		t.Fatalf("foreign DC call = %T, want MessagesEditInlineBotMessageWidgetDataRequest", dcInvoker.lastCall())
	}

	if err := client.SetInlineGameScore(context.Background(), inlineID, 7, 42, false, true); err != nil {
		t.Fatalf("SetInlineGameScore() error: %v", err)
	}
	req, ok := dcInvoker.lastCall().(*tg.MessagesSetInlineGameScoreRequest)
	if !ok {
		t.Fatalf("foreign DC call = %T, want MessagesSetInlineGameScoreRequest", dcInvoker.lastCall())
	}
	if req.ID != inlineID || !req.EditMessage || req.Force {
		t.Errorf("request = %#v, want the inline message edited without force", req)
	}
	if dcInvoker.callCount() != 2 {
		t.Errorf("foreign DC calls = %d, want 2", dcInvoker.callCount())
	}
}
