package telegram

import (
	"testing"

	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/tg"
)

func TestDeleteEphemeralMessage(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	inv.setResult(tg.EphemeralDeleteMessageTypeID, &tg.BoolTrue{})

	deleted, err := c.DeleteEphemeralMessage(t.Context(), 0, 10, 77)
	if err != nil || !deleted {
		t.Fatalf("DeleteEphemeralMessage = %v, %v", deleted, err)
	}
	req, ok := inv.lastCall().(*tg.EphemeralDeleteMessageRequest)
	if !ok || req.ID != 77 || req.Peer != nil {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	if receiver, ok := req.ReceiverID.(*tg.InputUser); !ok || receiver.UserID != 10 {
		t.Fatalf("receiver = %#v", req.ReceiverID)
	}

	if _, err := c.DeleteEphemeralMessage(t.Context(), 10, 0, 77); err != nil {
		t.Fatalf("DeleteEphemeralMessage: %v", err)
	}
	req, ok = inv.lastCall().(*tg.EphemeralDeleteMessageRequest)
	if !ok {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	if peer, ok := req.Peer.(*tg.InputPeerUser); !ok || peer.UserID != 10 {
		t.Fatalf("peer = %#v", req.Peer)
	}
	if _, ok := req.ReceiverID.(*tg.InputUserSelf); !ok {
		t.Fatalf("receiver = %#v", req.ReceiverID)
	}
}

func TestEditEphemeralMessageTextAndCaption(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})

	msg, err := c.EditEphemeralMessageText(t.Context(), 0, 10, 77, "<b>Hi</b>", &params.EditMessage{ParseMode: "html", InvertMedia: true})
	if err != nil {
		t.Fatalf("EditEphemeralMessageText: %v", err)
	}
	if msg == nil || msg.ID != 1 {
		t.Fatalf("message = %+v", msg)
	}
	req, ok := inv.lastCall().(*tg.EphemeralEditMessageRequest)
	if !ok || req.Message != "Hi" || len(req.Entities) != 1 || !req.InvertMedia || req.Media != nil {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	if _, err := c.EditEphemeralMessageCaption(t.Context(), 0, 10, 77, "cap"); err != nil {
		t.Fatalf("EditEphemeralMessageCaption: %v", err)
	}
	req, ok = inv.lastCall().(*tg.EphemeralEditMessageRequest)
	if !ok || req.Message != "cap" || req.InvertMedia {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestEditEphemeralMessageMediaAndReplyMarkup(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	media := &tg.InputMediaPhoto{ID: &tg.InputPhoto{ID: 5}}

	if _, err := c.EditEphemeralMessageMedia(t.Context(), 0, 10, 77, media, &params.EditMessage{Caption: "cap"}); err != nil {
		t.Fatalf("EditEphemeralMessageMedia: %v", err)
	}
	req, ok := inv.lastCall().(*tg.EphemeralEditMessageRequest)
	if !ok || req.Media != tg.InputMediaClass(media) || req.Message != "cap" {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	if _, err := c.EditEphemeralMessageMedia(t.Context(), 0, 10, 77, nil); err == nil {
		t.Fatal("EditEphemeralMessageMedia accepted nil media")
	}

	markup := &tg.ReplyInlineMarkup{Rows: []*tg.KeyboardInlineButtonRow{}}
	if _, err := c.EditEphemeralMessageReplyMarkup(t.Context(), 0, 10, 77, markup); err != nil {
		t.Fatalf("EditEphemeralMessageReplyMarkup: %v", err)
	}
	req, ok = inv.lastCall().(*tg.EphemeralEditMessageRequest)
	if !ok || req.ReplyMarkup == nil || req.Message != "" || req.Media != nil {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}
