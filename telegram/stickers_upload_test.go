package telegram

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// stickerUploadDocument is the document the mock upload returns.
func stickerUploadDocument() *tg.MessageMediaDocument {
	return &tg.MessageMediaDocument{Document: &tg.Document{
		ID: 7, AccessHash: 8, FileReference: []byte("fr"), Date: 1, DCID: 2, MimeType: "image/png", Size: 12,
	}}
}

// newStickerUploadClient returns a connected client whose upload parts and
// uploadMedia call succeed, with every call recorded.
func newStickerUploadClient(t *testing.T) (*Client, *mockMessagesInvoker) {
	t.Helper()
	c, inv := newClientWithMock(t)
	inv.setResult(tg.UploadSaveFilePartTypeID, &tg.BoolTrue{})
	inv.setResult(tg.UploadSaveBigFilePartTypeID, &tg.BoolTrue{})
	inv.setResult(tg.MessagesUploadMediaTypeID, stickerUploadDocument())
	return c, inv
}

func uploadMediaCall(t *testing.T, inv *mockMessagesInvoker) *tg.InputMediaUploadedDocument {
	t.Helper()
	for i := inv.callCount() - 1; i >= 0; i-- {
		if req, ok := inv.callAt(t, i).(*tg.MessagesUploadMediaRequest); ok {
			media, ok := req.Media.(*tg.InputMediaUploadedDocument)
			if !ok {
				t.Fatalf("upload media = %T, want InputMediaUploadedDocument", req.Media)
			}
			return media
		}
	}
	t.Fatal("no MessagesUploadMediaRequest recorded")
	return nil
}

func TestStickerFileDescription(t *testing.T) {
	tests := []struct {
		format   StickerFormat
		name     string
		wantName string
		wantMIME string
	}{
		{StickerFormatStatic, "smile.png", "smile.png", "image/png"},
		{StickerFormatStatic, "smile.webp", "smile.webp", "image/webp"},
		// A name that does not match the format falls back to the default name.
		{StickerFormatStatic, "smile", "sticker.png", "image/png"},
		{StickerFormatStatic, "smile.tgs", "sticker.png", "image/png"},
		{StickerFormatAnimated, "smile.tgs", "smile.tgs", "application/x-tgsticker"},
		{StickerFormatAnimated, "smile", "sticker.tgs", "application/x-tgsticker"},
		{StickerFormatVideo, "clip.webm", "clip.webm", "video/webm"},
		{StickerFormatVideo, "clip.mp4", "sticker.webm", "video/webm"},
	}
	for _, tt := range tests {
		gotName, gotMIME, err := stickerFileDescription(tt.format, tt.name)
		if err != nil {
			t.Fatalf("stickerFileDescription(%q, %q) error: %v", tt.format, tt.name, err)
		}
		if gotName != tt.wantName || gotMIME != tt.wantMIME {
			t.Errorf("stickerFileDescription(%q, %q) = %q, %q, want %q, %q", tt.format, tt.name, gotName, gotMIME, tt.wantName, tt.wantMIME)
		}
	}
	if _, _, err := stickerFileDescription("vector", "a.svg"); err == nil {
		t.Error("stickerFileDescription with an unknown format did not fail")
	}
	for name, want := range map[string]StickerFormat{
		"a.tgs": StickerFormatAnimated, "A.TGS": StickerFormatAnimated,
		"a.webm": StickerFormatVideo, "a.png": StickerFormatStatic, "a": StickerFormatStatic,
	} {
		if got := stickerFormatFromName(name); got != want {
			t.Errorf("stickerFormatFromName(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestUploadStickerFile_Local(t *testing.T) {
	c, inv := newStickerUploadClient(t)

	item, err := c.UploadStickerFile(context.Background(), types.FromBytes([]byte("png-bytes"), "smile.png"),
		&UploadStickerFileOption{Emoji: []string{"😀"}, Keywords: []string{"happy", "smile"}})
	if err != nil {
		t.Fatalf("UploadStickerFile() error: %v", err)
	}
	document, ok := item.Document.(*tg.InputDocument)
	if !ok || document.ID != 7 || document.AccessHash != 8 || string(document.FileReference) != "fr" {
		t.Fatalf("item document = %#v, want the uploaded document", item.Document)
	}
	if item.Emoji != "😀" || item.Keywords != "happy,smile" || item.MaskCoords != nil {
		t.Errorf("item = %#v, want the emoji and joined keywords of a regular sticker", item)
	}

	media := uploadMediaCall(t, inv)
	if media.MimeType != "image/png" || media.File == nil {
		t.Errorf("media = %#v, want the uploaded PNG file", media)
	}
	if len(media.Attributes) != 2 {
		t.Fatalf("attributes = %#v, want a file name and a sticker attribute", media.Attributes)
	}
	if name, ok := media.Attributes[0].(*tg.DocumentAttributeFilename); !ok || name.FileName != "smile.png" {
		t.Errorf("file name attribute = %#v, want smile.png", media.Attributes[0])
	}
	sticker, ok := media.Attributes[1].(*tg.DocumentAttributeSticker)
	if !ok || sticker.Alt != "😀" || sticker.Mask || sticker.MaskCoords != nil {
		t.Errorf("sticker attribute = %#v, want a regular sticker with the emoji", media.Attributes[1])
	} else if _, empty := sticker.Stickerset.(*tg.InputStickerSetEmpty); !empty {
		t.Errorf("sticker set = %T, want InputStickerSetEmpty", sticker.Stickerset)
	}
}

func TestUploadStickerFile_MaskFromPath(t *testing.T) {
	c, inv := newStickerUploadClient(t)
	path := filepath.Join(t.TempDir(), "mask.tgs")
	if err := os.WriteFile(path, []byte("tgs-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	mask := &tg.MaskCoords{N: 1, X: -0.5, Y: 0.5, Zoom: 1}

	item, err := c.UploadStickerFile(context.Background(), types.Path(path), &UploadStickerFileOption{
		OwnerID:      10,
		Emoji:        []string{"🙂"},
		MaskPosition: mask,
	})
	if err != nil {
		t.Fatalf("UploadStickerFile() error: %v", err)
	}
	if item.MaskCoords != mask || item.Emoji != "🙂" || item.Keywords != "" {
		t.Errorf("item = %#v, want the mask sticker", item)
	}
	media := uploadMediaCall(t, inv)
	// The .tgs extension selects the animated format and the name is kept.
	if media.MimeType != "application/x-tgsticker" {
		t.Errorf("MIME type = %q, want the TGS type", media.MimeType)
	}
	sticker, ok := media.Attributes[1].(*tg.DocumentAttributeSticker)
	if !ok || !sticker.Mask || sticker.MaskCoords != mask {
		t.Errorf("sticker attribute = %#v, want a mask placed on the face", media.Attributes[1])
	}
}

func TestUploadStickerFile_ExistingDocumentSkipsUpload(t *testing.T) {
	c, inv := newClientWithMock(t)

	item, err := c.UploadStickerFile(context.Background(), types.FromIDs(7, 8, []byte("fr")),
		&UploadStickerFileOption{Emoji: []string{"😀"}})
	if err != nil {
		t.Fatalf("UploadStickerFile() error: %v", err)
	}
	document, ok := item.Document.(*tg.InputDocument)
	if !ok || document.ID != 7 || document.AccessHash != 8 || string(document.FileReference) != "fr" {
		t.Fatalf("item document = %#v, want the existing document", item.Document)
	}
	if inv.callCount() != 0 {
		t.Errorf("RPC calls = %d, want none for a document already on Telegram", inv.callCount())
	}
}

func TestUploadStickerFile_Rejections(t *testing.T) {
	c, inv := newStickerUploadClient(t)

	if _, err := c.UploadStickerFile(context.Background(), nil); !errors.Is(err, ErrMediaNil) {
		t.Errorf("nil file error = %v, want ErrMediaNil", err)
	}
	if _, err := c.UploadStickerFile(context.Background(), types.URL("https://example.com/a.png")); err == nil {
		t.Error("a URL was accepted")
	}
	unknown := StickerFormat("vector")
	if _, err := c.UploadStickerFile(context.Background(), types.FromBytes([]byte("x"), "a.svg"), &UploadStickerFileOption{Format: unknown}); err == nil {
		t.Error("an unknown sticker format was accepted")
	}
	if inv.callCount() != 0 {
		t.Errorf("RPC calls = %d, want none for rejected inputs", inv.callCount())
	}
}

func stickerDocument(id int64, emoji string) *tg.Document {
	return &tg.Document{
		ID: id, AccessHash: id * 10, FileReference: []byte("fr"), Date: 1, DCID: 2, MimeType: "image/webp", Size: 5,
		Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeSticker{Alt: emoji}},
	}
}

func TestSearchStickersByEmoji(t *testing.T) {
	c, inv := newClientWithQueue(t,
		&tg.MessagesFoundStickers{NextOffset: 40, Stickers: []tg.DocumentClass{
			stickerDocument(1, "😀"), stickerDocument(2, "😀"),
		}},
		&tg.MessagesFoundStickers{Stickers: []tg.DocumentClass{stickerDocument(3, "😀")}},
	)

	stickers, err := c.SearchStickersByEmoji(context.Background(), []string{"😀", "😃"},
		&SearchStickersByEmojiOption{Query: "happy", CustomEmoji: true, LanguageCodes: []string{"en"}, Limit: 3})
	if err != nil {
		t.Fatalf("SearchStickersByEmoji() error: %v", err)
	}
	if len(stickers) != 3 {
		t.Fatalf("stickers = %d, want 3 across two pages", len(stickers))
	}
	if inv.callCount() != 2 {
		t.Fatalf("RPC calls = %d, want 2", inv.callCount())
	}
	first, ok := inv.callAt(t, 0).(*tg.MessagesSearchStickersRequest)
	if !ok {
		t.Fatalf("call 0 = %T, want MessagesSearchStickersRequest", inv.callAt(t, 0))
	}
	if first.Q != "happy" || first.Emoticon != "😀😃" || !first.Emojis || len(first.LangCode) != 1 {
		t.Errorf("request = %#v, want a custom emoji search for the joined emoji", first)
	}
	if first.Offset != 0 || first.Limit != 3 {
		t.Errorf("first offset/limit = %d/%d, want 0/3", first.Offset, first.Limit)
	}
	// The second page starts at the offset the server named.
	second, ok := inv.callAt(t, 1).(*tg.MessagesSearchStickersRequest)
	if !ok || second.Offset != 40 {
		t.Errorf("second request = %#v (%T), want offset 40", inv.callAt(t, 1), inv.callAt(t, 1))
	}
}

func TestSearchStickersByEmoji_LastPageKeepsStickers(t *testing.T) {
	c, inv := newClientWithQueue(t, &tg.MessagesFoundStickers{Stickers: []tg.DocumentClass{
		stickerDocument(1, "😎"), stickerDocument(2, "😎"), stickerDocument(3, "😎"),
	}})

	stickers, err := c.SearchStickersByEmoji(context.Background(), []string{"😎"})
	if err != nil {
		t.Fatalf("SearchStickersByEmoji() error: %v", err)
	}
	// No next offset: the page is the last one, and all of it is returned.
	if len(stickers) != 3 || inv.callCount() != 1 {
		t.Fatalf("stickers = %d in %d calls, want 3 in 1 call", len(stickers), inv.callCount())
	}
	if _, ok := inv.lastCall().(*tg.MessagesSearchStickersRequest); !ok {
		t.Fatalf("expected MessagesSearchStickersRequest, got %T", inv.lastCall())
	} else if req := inv.lastCall().(*tg.MessagesSearchStickersRequest); req.Emojis || req.Limit != 100 || req.LangCode != nil {
		t.Errorf("request = %#v, want a plain sticker search of one page", req)
	}
}
