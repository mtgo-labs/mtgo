package telegram

import (
	"errors"
	"testing"

	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

var testOwnedGift = &tg.InputSavedStarGiftUser{MsgID: 77}

func TestCraftGift(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	inv.setResult(tg.PaymentsCraftStarGiftTypeID, &tg.Updates{
		Updates: []tg.UpdateClass{&tg.UpdateNewMessage{Message: &tg.MessageService{
			ID:     5,
			PeerID: &tg.PeerUser{UserID: 10},
			Action: &tg.MessageActionStarGiftUnique{
				Craft: true,
				Gift:  &tg.StarGiftUnique{ID: 9, Title: "Crafted", Num: 1},
			},
		}}},
	})

	result, err := c.CraftGift(t.Context(), []tg.InputSavedStarGiftClass{testOwnedGift})
	if err != nil {
		t.Fatalf("CraftGift: %v", err)
	}
	if result == nil || !result.Success || result.Gift == nil || result.Gift.ID != 9 {
		t.Fatalf("result = %+v", result)
	}
	req, ok := inv.lastCall().(*tg.PaymentsCraftStarGiftRequest)
	if !ok || len(req.Stargift) != 1 {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	inv.setResult(tg.PaymentsCraftStarGiftTypeID, &tg.Updates{
		Updates: []tg.UpdateClass{&tg.UpdateStarGiftCraftFail{}},
	})
	if result, err = c.CraftGift(t.Context(), []tg.InputSavedStarGiftClass{testOwnedGift}); err != nil {
		t.Fatalf("CraftGift: %v", err)
	}
	if result == nil || result.Success || result.Gift != nil {
		t.Fatalf("failed result = %+v", result)
	}

	inv.setResult(tg.PaymentsCraftStarGiftTypeID, &tg.Updates{})
	if _, err = c.CraftGift(t.Context(), []tg.InputSavedStarGiftClass{testOwnedGift}); err == nil {
		t.Fatal("CraftGift succeeded without a craft result")
	}
	if _, err := c.CraftGift(t.Context(), nil); !errors.Is(err, ErrGiftRequired) {
		t.Fatalf("CraftGift without gifts = %v", err)
	}
}

func TestDeleteGift(t *testing.T) {
	c, inv := newClientWithMock(t)

	if err := c.DeleteGift(t.Context(), testOwnedGift); err != nil {
		t.Fatalf("DeleteGift: %v", err)
	}
	req, ok := inv.lastCall().(*tg.PaymentsDeleteStarGiftRequest)
	if !ok || req.Stargift != tg.InputSavedStarGiftClass(testOwnedGift) {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	if err := c.DeleteGift(t.Context(), nil); !errors.Is(err, ErrGiftRequired) {
		t.Fatalf("DeleteGift without gift = %v", err)
	}
}

func TestDropGiftOriginalDetails(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResult(tg.PaymentsGetPaymentFormTypeID, &tg.PaymentsPaymentForm{
		FormID:  9,
		Invoice: &tg.Invoice{Prices: []*tg.LabeledPrice{{Amount: 25}}},
	})
	inv.setResult(tg.PaymentsSendStarsFormTypeID, &tg.PaymentsPaymentResult{Updates: &tg.Updates{}})

	if err := c.DropGiftOriginalDetails(t.Context(), testOwnedGift, 10); !errors.Is(err, ErrNotEnoughStars) {
		t.Fatalf("DropGiftOriginalDetails with too few Stars = %v", err)
	}
	if inv.callCount() != 1 {
		t.Fatalf("calls = %d, want only the payment form", inv.callCount())
	}

	if err := c.DropGiftOriginalDetails(t.Context(), testOwnedGift, 25); err != nil {
		t.Fatalf("DropGiftOriginalDetails: %v", err)
	}
	form, ok := inv.lastCall().(*tg.PaymentsSendStarsFormRequest)
	if !ok || form.FormID != 9 {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	invoice, ok := form.Invoice.(*tg.InputInvoiceStarGiftDropOriginalDetails)
	if !ok || invoice.Stargift != tg.InputSavedStarGiftClass(testOwnedGift) {
		t.Fatalf("invoice = %#v", form.Invoice)
	}
}

func TestGiftAuctionBids(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	inv.setResult(tg.PaymentsGetPaymentFormTypeID, &tg.PaymentsPaymentForm{
		FormID:  11,
		Invoice: &tg.Invoice{Prices: []*tg.LabeledPrice{{Amount: 500}}},
	})
	inv.setResult(tg.PaymentsSendStarsFormTypeID, &tg.PaymentsPaymentVerificationNeeded{URL: "https://pay"})

	err := c.PlaceGiftAuctionBid(t.Context(), 9, 500, 0, "For you", true)
	var verification *PaymentVerificationNeededError
	if !errors.As(err, &verification) || verification.URL != "https://pay" {
		t.Fatalf("PlaceGiftAuctionBid = %v", err)
	}
	req, ok := inv.lastCall().(*tg.PaymentsSendStarsFormRequest)
	if !ok || req.FormID != 11 {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	invoice, ok := req.Invoice.(*tg.InputInvoiceStarGiftAuctionBid)
	if !ok || invoice.GiftID != 9 || invoice.BidAmount != 500 || !invoice.HideName || invoice.UpdateBid {
		t.Fatalf("invoice = %#v", req.Invoice)
	}
	if invoice.Message == nil || invoice.Message.Text != "For you" || len(invoice.Message.Entities) != 0 {
		t.Fatalf("message = %#v", invoice.Message)
	}
	if self, ok := invoice.Peer.(*tg.InputPeerSelf); !ok || self == nil {
		t.Fatalf("peer = %#v", invoice.Peer)
	}

	if err := c.IncreaseGiftAuctionBid(t.Context(), 9, 600); err == nil {
		t.Fatal("IncreaseGiftAuctionBid skipped verification")
	}
	req, ok = inv.lastCall().(*tg.PaymentsSendStarsFormRequest)
	if !ok {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	invoice, ok = req.Invoice.(*tg.InputInvoiceStarGiftAuctionBid)
	if !ok || !invoice.UpdateBid || invoice.Peer != nil || invoice.BidAmount != 600 {
		t.Fatalf("invoice = %#v", req.Invoice)
	}
}

func savedGiftsPage() *tg.PaymentsSavedStarGifts {
	return &tg.PaymentsSavedStarGifts{
		Count:      2,
		NextOffset: "next",
		Gifts:      []*tg.SavedStarGift{{MsgID: 77, Gift: &tg.StarGift{ID: 9, Title: "Rose", Stars: 25}}},
		Users:      []tg.UserClass{&tg.User{ID: 10, FirstName: "Ann"}},
	}
}

func TestGetGiftsForCrafting(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResultPages(tg.PaymentsGetCraftStarGiftsTypeID, savedGiftsPage(), &tg.PaymentsSavedStarGifts{})

	gifts, next, err := c.GetGiftsForCrafting(t.Context(), 9, "", 0)
	if err != nil {
		t.Fatalf("GetGiftsForCrafting: %v", err)
	}
	if len(gifts) != 1 || gifts[0].ID != 9 || next != "next" {
		t.Fatalf("gifts = %+v next = %q", gifts, next)
	}
	req, ok := inv.lastCall().(*tg.PaymentsGetCraftStarGiftsRequest)
	if !ok || req.GiftID != 9 || req.Offset != "next" || req.Limit != 100 {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestGetChatGifts(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	inv.setResultPages(tg.PaymentsGetSavedStarGiftsTypeID, savedGiftsPage(), &tg.PaymentsSavedStarGifts{}, &tg.PaymentsSavedStarGifts{Count: 2})

	gifts, next, err := c.GetChatGifts(t.Context(), 10, &params.GetGifts{ExcludeUnsaved: true, Limit: 50})
	if err != nil {
		t.Fatalf("GetChatGifts: %v", err)
	}
	if len(gifts) != 1 || gifts[0].ID != 9 || gifts[0].MsgID != 77 || !gifts[0].IsSaved || next != "next" {
		t.Fatalf("gifts = %+v next = %q", gifts, next)
	}
	req, ok := inv.lastCall().(*tg.PaymentsGetSavedStarGiftsRequest)
	if !ok || !req.ExcludeUnsaved || req.Limit != 50 || req.Offset != "next" {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	count, err := c.GetChatGiftsCount(t.Context(), 10)
	if err != nil || count != 2 {
		t.Fatalf("GetChatGiftsCount = %d, %v", count, err)
	}
	req, ok = inv.lastCall().(*tg.PaymentsGetSavedStarGiftsRequest)
	if !ok || req.Limit != 1 {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestGetGiftUpgradePreviewAndTONBalance(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResult(tg.PaymentsGetStarGiftUpgradePreviewTypeID, &tg.PaymentsStarGiftUpgradePreview{
		Prices: []*tg.StarGiftUpgradePrice{{Date: 1, UpgradeStars: 100}},
	})

	preview, err := c.GetGiftUpgradePreview(t.Context(), 9)
	if err != nil {
		t.Fatalf("GetGiftUpgradePreview: %v", err)
	}
	if preview == nil || len(preview.Prices) != 1 || preview.Prices[0].StarCount != 100 {
		t.Fatalf("preview = %+v", preview)
	}

	inv.setResult(tg.PaymentsGetStarsTransactionsTypeID, &tg.PaymentsStarsStatus{Balance: &tg.StarsAmount{Amount: 7, Nanos: 5}})
	balance, err := c.GetTONBalance(t.Context())
	if err != nil || balance != 7 {
		t.Fatalf("GetTONBalance = %d, %v", balance, err)
	}
	req, ok := inv.lastCall().(*tg.PaymentsGetStarsTransactionsRequest)
	if !ok || !req.Ton || req.Peer == nil {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestSuggestBirthday(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})

	if err := c.SuggestBirthday(t.Context(), 10, types.Birthday{Day: 5, Month: 7}); err != nil {
		t.Fatalf("SuggestBirthday: %v", err)
	}
	req, ok := inv.lastCall().(*tg.UsersSuggestBirthdayRequest)
	if !ok || req.Birthday == nil || req.Birthday.Day != 5 || req.Birthday.Month != 7 || req.Birthday.Year != 0 {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	if err := c.SuggestBirthday(t.Context(), 10, types.Birthday{Year: 2000}); !errors.Is(err, ErrBirthdayRequired) {
		t.Fatalf("SuggestBirthday without a day = %v", err)
	}
}
