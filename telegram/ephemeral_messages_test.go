package telegram

import (
	"testing"

	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

func TestParseEphemeralMessage(t *testing.T) {
	rawUsers := []tg.UserClass{&tg.User{ID: 10, FirstName: "Bot"}}
	pm := types.NewPeerMapFromClasses(rawUsers, nil)
	m := types.ParseEphemeralMessage(&tg.EphemeralMessage{
		ID:         77,
		Out:        true,
		Noforwards: true,
		FromID:     &tg.PeerUser{UserID: 10},
		PeerID:     &tg.PeerUser{UserID: 20},
		ReceiverID: 20,
		Date:       1700000000,
		Message:    "hello",
		TopMsgID:   5,
	}, pm)
	if m == nil {
		t.Fatal("ParseEphemeralMessage() = nil")
	}
	if m.EphemeralMessageID != 77 || m.ReceiverUserID != 20 {
		t.Fatalf("message = %#v", m)
	}
	if m.Text != "hello" || !m.Out || !m.HasProtectedContent {
		t.Fatalf("message = %#v", m)
	}
	if m.FromID != 10 || m.ChatID != 20 {
		t.Fatalf("from = %d chat = %d", m.FromID, m.ChatID)
	}

	if types.ParseEphemeralMessage(nil, pm) != nil {
		t.Error("expected nil for a nil raw message")
	}
}

func TestSendMessageEphemeral(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	c.CachePeer(20, &tg.InputPeerUser{UserID: 20, AccessHash: 30})
	inv.setResult(tg.EphemeralSendMessageTypeID, &tg.Updates{
		Updates: []tg.UpdateClass{
			&tg.UpdateNewEphemeralMessage{
				Message: &tg.EphemeralMessage{
					ID:         77,
					FromID:     &tg.PeerUser{UserID: 10},
					PeerID:     &tg.PeerUser{UserID: 20},
					ReceiverID: 20,
					Message:    "hi",
				},
			},
		},
		Users: []tg.UserClass{},
		Chats: []tg.ChatClass{},
	})

	msg, err := c.SendMessage(t.Context(), 10, "hi", &params.SendMessage{
		Ephemeral: &params.EphemeralMessageParameters{
			ReceiverUserID:              20,
			CallbackQueryID:             9,
			ReplaceCallbackQueryMessage: true,
		},
		NoForwards:  true,
		InvertMedia: true,
	})
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if msg == nil || msg.EphemeralMessageID != 77 || msg.ReceiverUserID != 20 || msg.Text != "hi" {
		t.Fatalf("message = %#v", msg)
	}
	req, ok := inv.lastCall().(*tg.EphemeralSendMessageRequest)
	if !ok {
		t.Fatalf("expected EphemeralSendMessageRequest, got %T", inv.lastCall())
	}
	if !req.Anchor || !req.Noforwards || !req.InvertMedia || req.QueryID != 9 || req.Message != "hi" {
		t.Fatalf("request = %#v", req)
	}
	if receiver, ok := req.ReceiverID.(*tg.InputUser); !ok || receiver.UserID != 20 {
		t.Fatalf("receiver = %#v", req.ReceiverID)
	}
	if peer, ok := req.Peer.(*tg.InputPeerUser); !ok || peer.UserID != 10 {
		t.Fatalf("peer = %#v", req.Peer)
	}
	if req.ReplyTo != nil {
		t.Errorf("replyTo = %#v, want nil", req.ReplyTo)
	}
}

func TestSendMessageEphemeralWithPreview(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	c.CachePeer(20, &tg.InputPeerUser{UserID: 20, AccessHash: 30})
	inv.setResult(tg.EphemeralSendMessageTypeID, &tg.Updates{
		Updates: []tg.UpdateClass{
			&tg.UpdateNewEphemeralMessage{
				Message: &tg.EphemeralMessage{ID: 77, PeerID: &tg.PeerUser{UserID: 10}, ReceiverID: 20, Message: "look"},
			},
		},
		Users: []tg.UserClass{},
		Chats: []tg.ChatClass{},
	})

	if _, err := c.SendMessage(t.Context(), 10, "look", &params.SendMessage{
		Ephemeral:      &params.EphemeralMessageParameters{ReceiverUserID: 20},
		LinkPreviewURL: "https://example.com",
	}); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	req, ok := inv.lastCall().(*tg.EphemeralSendMessageRequest)
	if !ok {
		t.Fatalf("expected EphemeralSendMessageRequest, got %T", inv.lastCall())
	}
	webPage, ok := req.Media.(*tg.InputMediaWebPage)
	if !ok || webPage.URL != "https://example.com" || !webPage.Optional {
		t.Fatalf("media = %#v", req.Media)
	}
}

func TestClientToUpdateRoutesEphemeralUpdates(t *testing.T) {
	c, _ := NewClient(1, "hash", nil)
	rawUsers := []tg.UserClass{&tg.User{ID: 10, FirstName: "Bot"}}
	users := buildUserMap(rawUsers)
	pm := types.NewPeerMapFromClasses(rawUsers, nil)

	upd := c.toUpdate(&tg.UpdateNewEphemeralMessage{
		Message: &tg.EphemeralMessage{ID: 77, Message: "hi", FromID: &tg.PeerUser{UserID: 10}},
	}, users, buildChatMap(nil), pm)
	if upd.Message == nil || upd.Message.EphemeralMessageID != 77 || upd.Message.Text != "hi" {
		t.Fatalf("Message = %+v", upd.Message)
	}

	upd = c.toUpdate(&tg.UpdateEditEphemeralMessage{
		Message: &tg.EphemeralMessage{ID: 78, Message: "edited"},
	}, users, buildChatMap(nil), pm)
	if upd.EditedMessage == nil || upd.EditedMessage.EphemeralMessageID != 78 {
		t.Fatalf("EditedMessage = %+v", upd.EditedMessage)
	}

	upd = c.toUpdate(&tg.UpdateDeleteEphemeralMessages{
		Peer: &tg.PeerChannel{ChannelID: 100},
		Ids:  []int32{1, 2},
	}, users, buildChatMap(nil), pm)
	if upd.DeletedMessages == nil || len(upd.DeletedMessages.Messages) != 2 {
		t.Fatalf("DeletedMessages = %+v", upd.DeletedMessages)
	}
	// The chat is named like for the other deleted channel messages.
	if upd.DeletedMessages.ChatID != 100 {
		t.Fatalf("ChatID = %d, want channel 100", upd.DeletedMessages.ChatID)
	}
}

func TestSendMediaEphemeral(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	c.CachePeer(20, &tg.InputPeerUser{UserID: 20, AccessHash: 30})
	inv.setResult(tg.EphemeralSendMessageTypeID, &tg.Updates{
		Updates: []tg.UpdateClass{
			&tg.UpdateNewEphemeralMessage{
				Message: &tg.EphemeralMessage{ID: 78, PeerID: &tg.PeerUser{UserID: 10}, ReceiverID: 20, Message: "look"},
			},
		},
		Users: []tg.UserClass{},
		Chats: []tg.ChatClass{},
	})
	media := &tg.InputMediaPhotoExternal{URL: "https://example.com/cat.jpg"}

	msg, err := c.SendMedia(t.Context(), 10, media, "<b>look</b>", &params.SendMessage{
		ParseMode: params.ParseModeHTML,
		Ephemeral: &params.EphemeralMessageParameters{ReceiverUserID: 20},
	})
	if err != nil {
		t.Fatalf("SendMedia: %v", err)
	}
	if msg == nil || msg.EphemeralMessageID != 78 {
		t.Fatalf("message = %#v", msg)
	}
	req, ok := inv.lastCall().(*tg.EphemeralSendMessageRequest)
	if !ok {
		t.Fatalf("expected EphemeralSendMessageRequest, got %T", inv.lastCall())
	}
	if req.Media != tg.InputMediaClass(media) || req.Message != "look" || len(req.Entities) != 1 {
		t.Fatalf("request = %#v", req)
	}
}

func TestSendMessageWithoutEphemeralIsUnchanged(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})

	if _, err := c.SendMessage(t.Context(), 10, "plain"); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if _, ok := inv.lastCall().(*tg.MessagesSendMessageRequest); !ok {
		t.Fatalf("expected MessagesSendMessageRequest, got %T", inv.lastCall())
	}
}
