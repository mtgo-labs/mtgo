package telegram

import (
	"testing"

	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

func testChecklist() *types.InputChecklist {
	return &types.InputChecklist{
		Title:             "Shopping",
		OthersCanAppend:   true,
		OthersCanComplete: true,
		Tasks: []types.InputChecklistTask{
			{ID: 1, Text: "Milk"},
			{ID: 2, Text: "<b>Bread</b>", ParseMode: "html"},
		},
	}
}

func TestSendChecklist(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})

	msg, err := c.SendChecklist(t.Context(), 10, testChecklist(), &params.SendChecklist{EffectID: func() *int64 { v := int64(5); return &v }()})
	if err != nil {
		t.Fatalf("SendChecklist: %v", err)
	}
	if msg == nil || msg.ID != 1 {
		t.Fatalf("message = %+v", msg)
	}
	req, ok := inv.lastCall().(*tg.MessagesSendMediaRequest)
	if !ok || req.Effect != 5 {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	assertChecklistMedia(t, req.Media)
}

func TestEditMessageChecklist(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})

	msg, err := c.EditMessageChecklist(t.Context(), 10, 77, testChecklist(), &params.EditMessage{InvertMedia: true})
	if err != nil {
		t.Fatalf("EditMessageChecklist: %v", err)
	}
	if msg == nil || msg.ID != 1 {
		t.Fatalf("message = %+v", msg)
	}
	req, ok := inv.lastCall().(*tg.MessagesEditMessageRequest)
	if !ok || req.ID != 77 || !req.InvertMedia {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	assertChecklistMedia(t, req.Media)
}

func assertChecklistMedia(t *testing.T, media tg.InputMediaClass) {
	t.Helper()
	todo, ok := media.(*tg.InputMediaTodo)
	if !ok || todo.Todo == nil || todo.Todo.Title.Text != "Shopping" {
		t.Fatalf("media = %#v", media)
	}
	list := todo.Todo
	if !list.OthersCanAppend || !list.OthersCanComplete || len(list.List) != 2 {
		t.Fatalf("todo list = %+v", list)
	}
	if list.List[0].ID != 1 || list.List[0].Title.Text != "Milk" || len(list.List[0].Title.Entities) != 0 {
		t.Fatalf("task 0 = %+v", list.List[0])
	}
	if list.List[1].Title.Text != "Bread" || len(list.List[1].Title.Entities) != 1 {
		t.Fatalf("task 1 = %+v", list.List[1])
	}
}

func TestChecklistValidation(t *testing.T) {
	c, _ := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})

	if _, err := c.SendChecklist(t.Context(), 10, nil); err == nil {
		t.Fatal("SendChecklist accepted a nil checklist")
	}
	checklist := testChecklist()
	checklist.Tasks[0].Entities = []*types.MessageEntity{{Type: types.MessageEntityTypeBold}}
	if _, err := c.SendChecklist(t.Context(), 10, checklist); err == nil {
		t.Fatal("SendChecklist accepted pre-built task entities")
	}
}

func TestSendPaidMedia(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})

	msg, err := c.SendPaidMedia(t.Context(), 10, 25, []PaidMediaItem{
		{File: FromIDs(500, 600, []byte{1, 2})},
		{File: URL("https://example.com/clip.mp4"), Video: true},
	}, "Exclusive", "order-7")
	if err != nil {
		t.Fatalf("SendPaidMedia: %v", err)
	}
	if msg == nil || msg.ID != 1 {
		t.Fatalf("message = %+v", msg)
	}
	req, ok := inv.lastCall().(*tg.MessagesSendMediaRequest)
	if !ok || req.Message != "Exclusive" {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	paid, ok := req.Media.(*tg.InputMediaPaidMedia)
	if !ok || paid.StarsAmount != 25 || paid.Payload != "order-7" || len(paid.ExtendedMedia) != 2 {
		t.Fatalf("media = %#v", req.Media)
	}
	photo, ok := paid.ExtendedMedia[0].(*tg.InputMediaPhoto)
	if !ok {
		t.Fatalf("photo = %#v", paid.ExtendedMedia[0])
	}
	if ref, ok := photo.ID.(*tg.InputPhoto); !ok || ref.ID != 500 || ref.AccessHash != 600 {
		t.Fatalf("photo reference = %#v", photo.ID)
	}
	if video, ok := paid.ExtendedMedia[1].(*tg.InputMediaDocumentExternal); !ok || video.URL != "https://example.com/clip.mp4" {
		t.Fatalf("video = %#v", paid.ExtendedMedia[1])
	}

	if _, err := c.SendPaidMedia(t.Context(), 10, 25, nil, "", ""); err == nil {
		t.Fatal("SendPaidMedia accepted no media")
	}
	if _, err := c.SendPaidMedia(t.Context(), 10, 25, []PaidMediaItem{{}}, "", ""); err == nil {
		t.Fatal("SendPaidMedia accepted an item without a file")
	}
}
