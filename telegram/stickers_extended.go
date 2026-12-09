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

// GetOwnedStickerSets returns the sticker sets installed by the logged-in
// user, fetching as many pages as needed to reach the limit (0 returns every
// installed set). The listing continues from the sticker set offsetStickerSetID
// names.
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - offsetStickerSetID: ID of the first sticker set to skip to; use 0 to
//     start from the beginning
//   - limit: maximum number of sticker sets to return; 0 returns every set
//
// Returns the sticker sets and the total number of installed sets.
func (c *StickerMethods) GetOwnedStickerSets(ctx context.Context, offsetStickerSetID int64, limit int32) ([]tg.StickerSetCoveredClass, int32, error) {
	c.Log.Debugf("GetOwnedStickerSets offset=%d limit=%d", offsetStickerSetID, limit)
	total := listingTotal(int(limit))
	size := int32(pageLimit(total, myStickersPageSize))
	sets := make([]tg.StickerSetCoveredClass, 0)
	var count int32
	for {
		result, err := c.Raw().MessagesGetMyStickers(ctx, &tg.MessagesGetMyStickersRequest{
			OffsetID: offsetStickerSetID,
			Limit:    size,
		})
		if err != nil {
			return nil, 0, fmt.Errorf("get my stickers: %w", err)
		}
		if len(result.Sets) == 0 {
			break
		}
		sets = append(sets, result.Sets...)
		count = result.Count
		if len(sets) >= total {
			break
		}
		// The next page starts right after the last sticker set of this one.
		offsetStickerSetID = stickerSetID(result.Sets[len(result.Sets)-1])
	}
	return trimListing(sets, total), count, nil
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
