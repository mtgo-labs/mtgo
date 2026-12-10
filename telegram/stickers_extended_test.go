package telegram

import (
	"testing"

	"github.com/mtgo-labs/mtgo/tg"
)

var testStickerSet = &tg.MessagesStickerSet{Set: &tg.StickerSet{ID: 9, ShortName: "animals"}}

func TestGetFavoriteStickers(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResult(tg.MessagesGetFavedStickersTypeID, &tg.MessagesFavedStickers{
		Stickers: []tg.DocumentClass{
			&tg.Document{ID: 5, Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeSticker{}}},
			&tg.Document{ID: 6},
		},
	})

	stickers, err := c.GetFavoriteStickers(t.Context())
	if err != nil {
		t.Fatalf("GetFavoriteStickers: %v", err)
	}
	if len(stickers) != 2 || stickers[0] == nil || stickers[1] == nil {
		t.Fatalf("stickers = %+v", stickers)
	}

	inv.setResult(tg.MessagesGetFavedStickersTypeID, &tg.MessagesFavedStickersNotModified{})
	if stickers, err = c.GetFavoriteStickers(t.Context()); err != nil || stickers != nil {
		t.Fatalf("not modified = %+v, %v", stickers, err)
	}
}

func TestGetOwnedStickerSets(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResultPages(tg.MessagesGetMyStickersTypeID,
		&tg.MessagesMyStickers{
			Count: 2,
			Sets:  []tg.StickerSetCoveredClass{&tg.StickerSetCovered{Set: &tg.StickerSet{ID: 9}}},
		},
		&tg.MessagesMyStickers{Count: 2})

	sets, count, err := c.GetOwnedStickerSets(t.Context(), 0, 0)
	if err != nil || len(sets) != 1 || count != 2 {
		t.Fatalf("GetOwnedStickerSets = %d sets, count %d, %v", len(sets), count, err)
	}
	req, ok := inv.lastCall().(*tg.MessagesGetMyStickersRequest)
	if !ok || req.Limit != 100 || req.OffsetID != 9 {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestReorderInstalledStickerSets(t *testing.T) {
	c, inv := newClientWithMock(t)

	if err := c.ReorderInstalledStickerSets(t.Context(), StickerSetCustomEmoji, []int64{3, 1, 2}); err != nil {
		t.Fatalf("ReorderInstalledStickerSets: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesReorderStickerSetsRequest)
	if !ok || req.Masks || !req.Emojis || len(req.Order) != 3 || req.Order[0] != 3 {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	if err := c.ReorderInstalledStickerSets(t.Context(), StickerSetMasks, []int64{7}); err != nil {
		t.Fatalf("ReorderInstalledStickerSets: %v", err)
	}
	req, ok = inv.lastCall().(*tg.MessagesReorderStickerSetsRequest)
	if !ok || !req.Masks || req.Emojis {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestStickerEdits(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResult(tg.StickersChangeStickerTypeID, testStickerSet)
	inv.setResult(tg.StickersSetStickerSetThumbTypeID, testStickerSet)
	sticker := &tg.InputDocument{ID: 5, AccessHash: 6, FileReference: []byte{1}}

	if _, err := c.SetStickerEmojiList(t.Context(), sticker, []string{"🐱", "🐈"}); err != nil {
		t.Fatalf("SetStickerEmojiList: %v", err)
	}
	req, ok := inv.lastCall().(*tg.StickersChangeStickerRequest)
	if !ok || req.Emoji != "🐱🐈" || req.Keywords != "" {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	if _, err := c.SetStickerKeywords(t.Context(), sticker, []string{"cat", "kitty"}); err != nil {
		t.Fatalf("SetStickerKeywords: %v", err)
	}
	req, ok = inv.lastCall().(*tg.StickersChangeStickerRequest)
	if !ok || req.Keywords != "cat,kitty" || req.Emoji != "" {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	set, err := c.SetStickerMaskPosition(t.Context(), sticker, 1, 0.5, 0.5, 2)
	if err != nil || set == nil {
		t.Fatalf("SetStickerMaskPosition = %+v, %v", set, err)
	}
	if stickerSet, ok := set.Set.(*tg.StickerSet); !ok || stickerSet.ID != 9 {
		t.Fatalf("set = %#v", set.Set)
	}
	req, ok = inv.lastCall().(*tg.StickersChangeStickerRequest)
	if !ok || req.MaskCoords == nil || req.MaskCoords.N != 1 || req.MaskCoords.Zoom != 2 {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	set, err = c.SetCustomEmojiStickerSetThumbnail(t.Context(), &tg.InputStickerSetShortName{ShortName: "emojis"}, 42)
	if err != nil || set == nil {
		t.Fatalf("SetCustomEmojiStickerSetThumbnail = %+v, %v", set, err)
	}
	thumb, ok := inv.lastCall().(*tg.StickersSetStickerSetThumbRequest)
	if !ok || thumb.ThumbDocumentID != 42 || thumb.Thumb != nil {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}
