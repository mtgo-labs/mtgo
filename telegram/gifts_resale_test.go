package telegram

import (
	"testing"

	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

func TestSearchGiftsForResale(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResultPages(tg.PaymentsGetResaleStarGiftsTypeID,
		&tg.PaymentsResaleStarGifts{
			Count:      2,
			Gifts:      []tg.StarGiftClass{&tg.StarGift{ID: 9, Title: "Rose", Stars: 25}},
			NextOffset: "next",
		},
		&tg.PaymentsResaleStarGifts{Count: 2},
	)

	gifts, next, err := c.SearchGiftsForResale(t.Context(), 9,
		&SearchGiftsForResaleOption{
			Order:       types.GiftForResaleOrderPriceAsc,
			ForCrafting: true,
			Attributes:  []types.GiftForResaleAttribute{types.UpgradedGiftAttributeIDModel{StickerID: 5}},
			Limit:       50,
		})
	if err != nil {
		t.Fatalf("SearchGiftsForResale: %v", err)
	}
	if len(gifts) != 1 || gifts[0].ID != 9 || next != "next" {
		t.Fatalf("gifts = %+v next = %q", gifts, next)
	}
	req, ok := inv.callAt(t, 0).(*tg.PaymentsGetResaleStarGiftsRequest)
	if !ok || !req.SortByPrice || req.SortByNum || !req.ForCraft || req.GiftID != 9 || req.Limit != 50 {
		t.Fatalf("first request = %#v", inv.callAt(t, 0))
	}
	model, ok := req.Attributes[0].(*tg.StarGiftAttributeIDModel)
	if len(req.Attributes) != 1 || !ok || model.DocumentID != 5 {
		t.Fatalf("attributes = %#v", req.Attributes)
	}
	req, ok = inv.lastCall().(*tg.PaymentsGetResaleStarGiftsRequest)
	if !ok || req.Offset != "next" || req.Limit != 50 {
		t.Fatalf("second request = %#v", inv.lastCall())
	}
}

func TestSearchGiftsForResale_Unfiltered(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResult(tg.PaymentsGetResaleStarGiftsTypeID, &tg.PaymentsResaleStarGifts{
		Count: 1,
		Gifts: []tg.StarGiftClass{&tg.StarGift{ID: 3, Title: "Plush", Stars: 50}},
	})

	gifts, next, err := c.SearchGiftsForResale(t.Context(), 3)
	if err != nil {
		t.Fatalf("SearchGiftsForResale: %v", err)
	}
	if len(gifts) != 1 || next != "" {
		t.Fatalf("gifts = %+v next = %q", gifts, next)
	}
	req, ok := inv.lastCall().(*tg.PaymentsGetResaleStarGiftsRequest)
	if !ok || req.SortByPrice || req.SortByNum || req.ForCraft || req.StarsOnly || req.Limit != 100 {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}
