package telegram

import (
	"context"
	"fmt"

	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// SearchGiftsForResaleOption configures a gift resale search.
type SearchGiftsForResaleOption struct {
	// Order selects the sorting of the results: by price, by the date the
	// price changed, or by model number. Without an order the gifts come by
	// the date their price changed.
	Order types.GiftForResaleOrder
	// ForCrafting keeps only the gifts that can craft an upgraded gift.
	ForCrafting bool
	// ForStars keeps only the gifts on sale for Stars.
	ForStars bool
	// Attributes keeps only the gifts whose model, symbol or backdrop is one
	// of these. Several of the same kind are all allowed; a kind that is left
	// out allows every value.
	Attributes []types.GiftForResaleAttribute
	// Offset is the pagination token of a previous page; empty starts from
	// the beginning.
	Offset string
	// Limit is the maximum number of gifts to return. Zero returns every gift.
	Limit int
}

// SearchGiftsForResale returns the upgraded gifts of a regular gift that are
// on sale, fetching as many pages as needed to reach the limit (0 returns
// every gift).
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - giftID: ID of the regular gift the upgraded gifts belong to
//   - opts: optional sorting, crafting and Stars filters, attribute filters,
//     pagination token and limit
//
// Returns the gifts and the pagination token of the page after the last one
// returned, empty once the listing is exhausted.
//
// Returns an error if:
//   - an RPC call fails
//
// Example:
//
//	gifts, _, err := client.SearchGiftsForResale(ctx, giftID,
//		&SearchGiftsForResaleOption{Order: types.GiftForResaleOrderPriceAsc, Limit: 50},
//	)
func (c *PaymentMethods) SearchGiftsForResale(ctx context.Context, giftID int64, opts ...*SearchGiftsForResaleOption) ([]*types.Gift, string, error) {
	c.Log.Debugf("SearchGiftsForResale gift_id=%d", giftID)
	opt := getOptDef(&SearchGiftsForResaleOption{}, opts...)
	total := absListingTotal(opt.Limit)
	size := int32(pageLimit(total, giftsPageSize))
	offset := opt.Offset
	gifts := make([]*types.Gift, 0)
	next := ""
	for {
		req := &tg.PaymentsGetResaleStarGiftsRequest{
			SortByPrice: opt.Order == types.GiftForResaleOrderPriceAsc || opt.Order == types.GiftForResaleOrderPriceDesc,
			SortByNum:   opt.Order == types.GiftForResaleOrderNumber,
			ForCraft:    opt.ForCrafting,
			StarsOnly:   opt.ForStars,
			GiftID:      giftID,
			Offset:      offset,
			Limit:       size,
		}
		for _, attribute := range opt.Attributes {
			req.Attributes = append(req.Attributes, attribute.GiftForResaleAttributeID())
		}
		result, err := c.Raw().PaymentsGetResaleStarGifts(ctx, req)
		if err != nil {
			return nil, "", fmt.Errorf("get resale star gifts: %w", err)
		}
		found := make([]*types.Gift, 0, len(result.Gifts))
		for _, gift := range result.Gifts {
			if parsed := types.ParseGift(gift); parsed != nil {
				found = append(found, parsed)
			}
		}
		if len(found) == 0 {
			break
		}
		gifts = append(gifts, found...)
		next = result.NextOffset
		if len(gifts) >= total || next == "" {
			break
		}
		offset = next
	}
	return trimListing(gifts, total), next, nil
}
