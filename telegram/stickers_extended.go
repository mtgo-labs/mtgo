package telegram

import (
	"context"
	"fmt"
	"strings"

	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// GetFavoriteStickers returns the stickers the logged-in user marked as
// favorites.
func (c *StickerMethods) GetFavoriteStickers(ctx context.Context) ([]*types.Sticker, error) {
	c.Log.Debugf("GetFavoriteStickers")
	result, err := c.Raw().MessagesGetFavedStickers(ctx, &tg.MessagesGetFavedStickersRequest{})
	if err != nil {
		return nil, fmt.Errorf("get faved stickers: %w", err)
	}
	faved, ok := result.(*tg.MessagesFavedStickers)
	if !ok {
		return nil, nil
	}
	return parseStickerDocuments(faved.Stickers), nil
}

// GetOwnedStickerSets returns the sticker sets owned by the logged-in user or
// bot, newest first, together with the total count. offsetStickerSetID starts
// the listing after that set and limit caps the page (0 for 100).
func (c *StickerMethods) GetOwnedStickerSets(ctx context.Context, offsetStickerSetID int64, limit int32) ([]tg.StickerSetCoveredClass, int32, error) {
	c.Log.Debugf("GetOwnedStickerSets offset=%d limit=%d", offsetStickerSetID, limit)
	if limit <= 0 {
		limit = 100
	}
	result, err := c.Raw().MessagesGetMyStickers(ctx, &tg.MessagesGetMyStickersRequest{
		OffsetID: offsetStickerSetID,
		Limit:    limit,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("get my stickers: %w", err)
	}
	return result.Sets, result.Count, nil
}

// StickerSetKind selects the family of sticker sets an operation applies to.
type StickerSetKind int

// Sticker set families, mirroring Bot API sticker set types.
const (
	// StickerSetRegular is a set of regular stickers.
	StickerSetRegular StickerSetKind = iota
	// StickerSetMasks is a set of masks.
	StickerSetMasks
	// StickerSetCustomEmoji is a set of custom emoji.
	StickerSetCustomEmoji
)

// ReorderInstalledStickerSets changes the display order of the installed
// sticker sets of one kind; stickerSetIDs lists the set IDs in the new order.
func (c *StickerMethods) ReorderInstalledStickerSets(ctx context.Context, kind StickerSetKind, stickerSetIDs []int64) error {
	c.Log.Debugf("ReorderInstalledStickerSets kind=%d sets=%d", kind, len(stickerSetIDs))
	_, err := c.Raw().MessagesReorderStickerSets(ctx, &tg.MessagesReorderStickerSetsRequest{
		Masks:  kind == StickerSetMasks,
		Emojis: kind == StickerSetCustomEmoji,
		Order:  stickerSetIDs,
	})
	return err
}

// SetStickerEmojiList replaces the emoji a sticker is found by; they are
// passed as a list and stored as one string. The updated set is returned.
func (c *StickerMethods) SetStickerEmojiList(ctx context.Context, sticker *tg.InputDocument, emojiList []string) (*tg.MessagesStickerSet, error) {
	return c.ChangeSticker(ctx, sticker, strings.Join(emojiList, ""), "")
}

// SetStickerKeywords replaces the search keywords of a sticker with the given
// comma-separated list. The updated set is returned.
func (c *StickerMethods) SetStickerKeywords(ctx context.Context, sticker *tg.InputDocument, keywords []string) (*tg.MessagesStickerSet, error) {
	return c.ChangeSticker(ctx, sticker, "", strings.Join(keywords, ","))
}

// SetStickerMaskPosition moves a mask sticker on the face: n selects the
// point (1 eyes, 2 mouth, 3 forehead...), and x, y, zoom position and scale
// it there. The updated set is returned.
func (c *StickerMethods) SetStickerMaskPosition(ctx context.Context, sticker *tg.InputDocument, n int32, x, y, zoom float64) (*tg.MessagesStickerSet, error) {
	c.Log.Debugf("SetStickerMaskPosition n=%d", n)
	result, err := c.Raw().StickersChangeSticker(ctx, &tg.StickersChangeStickerRequest{
		Sticker: sticker,
		MaskCoords: &tg.MaskCoords{
			N:    n,
			X:    x,
			Y:    y,
			Zoom: zoom,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("set sticker mask position: %w", err)
	}
	return unwrapStickerSet(result)
}

// SetCustomEmojiStickerSetThumbnail sets the thumbnail of a custom emoji
// sticker set to the given custom emoji document; 0 removes the thumbnail.
// The updated set is returned.
func (c *StickerMethods) SetCustomEmojiStickerSetThumbnail(ctx context.Context, set tg.InputStickerSetClass, customEmojiDocumentID int64) (*tg.MessagesStickerSet, error) {
	c.Log.Debugf("SetCustomEmojiStickerSetThumbnail emoji=%d", customEmojiDocumentID)
	result, err := c.Raw().StickersSetStickerSetThumb(ctx, &tg.StickersSetStickerSetThumbRequest{
		Stickerset:      set,
		ThumbDocumentID: customEmojiDocumentID,
	})
	if err != nil {
		return nil, fmt.Errorf("set custom emoji sticker set thumbnail: %w", err)
	}
	return unwrapStickerSet(result)
}
