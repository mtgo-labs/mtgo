package telegram

import (
	"context"
	"fmt"

	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// CraftGift crafts several upgraded gifts into a new one. The result reports
// success together with the crafted gift, or failure when the server rejects
// the craft.
func (c *PaymentMethods) CraftGift(ctx context.Context, gifts []tg.InputSavedStarGiftClass) (*types.CraftGiftResult, error) {
	c.Log.Debugf("CraftGift gifts=%d", len(gifts))
	if len(gifts) == 0 {
		return nil, ErrGiftRequired
	}
	result, err := c.Raw().PaymentsCraftStarGift(ctx, &tg.PaymentsCraftStarGiftRequest{
		Stargift: gifts,
	})
	if err != nil {
		return nil, fmt.Errorf("craft gift: %w", err)
	}
	updates, ok := result.(*tg.Updates)
	if !ok {
		return nil, fmt.Errorf("craft gift: unexpected result type %T", result)
	}
	for _, update := range updates.Updates {
		switch changed := update.(type) {
		case *tg.UpdateStarGiftCraftFail:
			return &types.CraftGiftResult{}, nil
		case *tg.UpdateNewMessage:
			if gift := craftedGift(changed.Message); gift != nil {
				return &types.CraftGiftResult{Success: true, Gift: gift}, nil
			}
		}
	}
	return nil, fmt.Errorf("craft gift: no craft result in updates")
}

// craftedGift returns the gift of the service message that announces a craft.
func craftedGift(message tg.MessageClass) *types.Gift {
	service, ok := message.(*tg.MessageService)
	if !ok {
		return nil
	}
	switch action := service.Action.(type) {
	case *tg.MessageActionStarGiftUnique:
		return types.ParseGift(action.Gift)
	case *tg.MessageActionStarGift:
		return types.ParseGift(action.Gift)
	default:
		return nil
	}
}

// DeleteGift deletes a gift from the gifts page of the logged-in user.
func (c *PaymentMethods) DeleteGift(ctx context.Context, gift tg.InputSavedStarGiftClass) error {
	c.Log.Debugf("DeleteGift")
	if gift == nil {
		return ErrGiftRequired
	}
	_, err := c.Raw().PaymentsDeleteStarGift(ctx, &tg.PaymentsDeleteStarGiftRequest{
		Stargift: gift,
	})
	return err
}

// DropGiftOriginalDetails removes the original sender and recipient from an
// upgraded gift, paying starCount Stars for it (0 accepts the server's price).
func (c *PaymentMethods) DropGiftOriginalDetails(ctx context.Context, gift tg.InputSavedStarGiftClass, starCount int64) error {
	c.Log.Debugf("DropGiftOriginalDetails stars=%d", starCount)
	if gift == nil {
		return ErrGiftRequired
	}
	_, err := c.payStarGiftInvoice(ctx, &tg.InputInvoiceStarGiftDropOriginalDetails{Stargift: gift}, starCount)
	return err
}

// PlaceGiftAuctionBid places a bid of starCount Stars on a gift that is being
// auctioned. recipientID is the user the gift is for (0 for the caller),
// message accompanies the gift, and isPrivate hides the bidder's name.
// A verification URL is returned through *PaymentVerificationNeededError when
// the payment needs extra confirmation.
func (c *PaymentMethods) PlaceGiftAuctionBid(ctx context.Context, giftID int64, starCount int64, recipientID int64, message string, isPrivate bool) error {
	c.Log.Debugf("PlaceGiftAuctionBid gift_id=%d stars=%d", giftID, starCount)
	peer, err := resolvePeer(ctx, c.Client, recipientID)
	if err != nil {
		return fmt.Errorf("resolve recipient: %w", err)
	}
	invoice := &tg.InputInvoiceStarGiftAuctionBid{
		Peer:      peer,
		GiftID:    giftID,
		BidAmount: starCount,
		HideName:  isPrivate,
	}
	if message != "" {
		text, entities, err := c.parseText(message, "")
		if err != nil {
			return fmt.Errorf("parse message: %w", err)
		}
		invoice.Message = &tg.TextWithEntities{Text: text, Entities: entities}
	}
	_, err = c.payStarGiftInvoice(ctx, invoice, starCount)
	return err
}

// IncreaseGiftAuctionBid raises the caller's earlier bid on a gift auction to
// starCount Stars.
func (c *PaymentMethods) IncreaseGiftAuctionBid(ctx context.Context, giftID int64, starCount int64) error {
	c.Log.Debugf("IncreaseGiftAuctionBid gift_id=%d stars=%d", giftID, starCount)
	_, err := c.payStarGiftInvoice(ctx, &tg.InputInvoiceStarGiftAuctionBid{
		GiftID:    giftID,
		BidAmount: starCount,
		UpdateBid: true,
	}, starCount)
	return err
}

// payStarGiftInvoice fetches the Stars payment form of a gift invoice and
// submits it. The form's price must not exceed starCount.
func (c *PaymentMethods) payStarGiftInvoice(ctx context.Context, invoice tg.InputInvoiceClass, starCount int64) (*tg.PaymentsPaymentResult, error) {
	rawForm, err := c.Raw().PaymentsGetPaymentForm(ctx, &tg.PaymentsGetPaymentFormRequest{
		Invoice: invoice,
	})
	if err != nil {
		return nil, fmt.Errorf("get payment form: %w", err)
	}
	form, ok := rawForm.(*tg.PaymentsPaymentForm)
	if !ok {
		return nil, fmt.Errorf("get payment form: unexpected result %T", rawForm)
	}
	if form.Invoice != nil && len(form.Invoice.Prices) > 0 && form.Invoice.Prices[0].Amount > starCount {
		return nil, fmt.Errorf("%w: the price is %d Stars, only %d given", ErrNotEnoughStars,
			form.Invoice.Prices[0].Amount, starCount)
	}
	result, err := c.Raw().PaymentsSendStarsForm(ctx, &tg.PaymentsSendStarsFormRequest{
		FormID:  form.FormID,
		Invoice: invoice,
	})
	if err != nil {
		return nil, fmt.Errorf("send stars form: %w", err)
	}
	switch paid := result.(type) {
	case *tg.PaymentsPaymentResult:
		return paid, nil
	case *tg.PaymentsPaymentVerificationNeeded:
		return nil, &PaymentVerificationNeededError{URL: paid.URL}
	default:
		return nil, fmt.Errorf("send stars form: unexpected result %T", result)
	}
}

// GetGiftsForCrafting returns the upgraded gifts of the logged-in user that
// can craft a gift, fetching as many pages as needed to reach the limit (0
// returns every gift).
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - giftID: ID of the regular gift the upgraded gifts belong to
//   - offset: pagination token of a previous page; empty starts from the
//     beginning
//   - limit: maximum number of gifts to return; 0 returns every gift
//
// Returns the gifts and the pagination token of the page after the last one
// returned, empty once the listing is exhausted.
func (c *PaymentMethods) GetGiftsForCrafting(ctx context.Context, giftID int64, offset string, limit int32) ([]*types.Gift, string, error) {
	c.Log.Debugf("GetGiftsForCrafting gift_id=%d limit=%d", giftID, limit)
	total := absListingTotal(int(limit))
	size := int32(pageLimit(total, giftsPageSize))
	gifts := make([]*types.Gift, 0)
	next := ""
	for {
		result, err := c.Raw().PaymentsGetCraftStarGifts(ctx, &tg.PaymentsGetCraftStarGiftsRequest{
			GiftID: giftID,
			Offset: offset,
			Limit:  size,
		})
		if err != nil {
			return nil, "", fmt.Errorf("get craft star gifts: %w", err)
		}
		found := parseSavedGifts(result)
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

// GetChatGifts returns the gifts a chat received and kept, fetching as many
// pages as needed to reach the limit of opts (0 returns every gift).
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - chatID: the chat whose gifts to list
//   - opts: optional filters, collection, sorting, pagination token and limit
//
// Returns the gifts and the pagination token of the page after the last one
// returned, empty once the listing is exhausted.
func (c *PaymentMethods) GetChatGifts(ctx context.Context, chatID int64, opts ...*params.GetGifts) ([]*types.Gift, string, error) {
	c.Log.Debugf("GetChatGifts chat_id=%d", chatID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, "", fmt.Errorf("resolve peer: %w", err)
	}
	opt := params.GetOptDef(&params.GetGifts{}, opts...)
	total := absListingTotal(int(opt.Limit))
	size := int32(pageLimit(total, giftsPageSize))
	offset := opt.Offset
	gifts := make([]*types.Gift, 0)
	next := ""
	for {
		result, err := c.Raw().PaymentsGetSavedStarGifts(ctx, savedGiftsRequest(peer, opt, offset, size))
		if err != nil {
			return nil, "", fmt.Errorf("get saved star gifts: %w", err)
		}
		found := parseSavedGifts(result)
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

// GetChatGiftsCount returns how many gifts a chat's profile displays.
func (c *PaymentMethods) GetChatGiftsCount(ctx context.Context, chatID int64) (int32, error) {
	c.Log.Debugf("GetChatGiftsCount chat_id=%d", chatID)
	result, err := c.GetSavedGifts(ctx, chatID, &params.GetGifts{Limit: 1})
	if err != nil {
		return 0, err
	}
	return result.Count, nil
}

func parseSavedGifts(result *tg.PaymentsSavedStarGifts) []*types.Gift {
	if result == nil {
		return nil
	}
	pm := types.NewPeerMapFromClasses(result.Users, result.Chats)
	gifts := make([]*types.Gift, 0, len(result.Gifts))
	for _, saved := range result.Gifts {
		if parsed := types.ParseGiftFromSaved(saved, pm); parsed != nil {
			gifts = append(gifts, parsed)
		}
	}
	return gifts
}

// GetGiftUpgradePreview returns the attributes a gift may receive when
// upgraded, and the prices of the upgrade tiers.
func (c *PaymentMethods) GetGiftUpgradePreview(ctx context.Context, giftID int64) (*types.GiftUpgradePreview, error) {
	c.Log.Debugf("GetGiftUpgradePreview gift_id=%d", giftID)
	result, err := c.Raw().PaymentsGetStarGiftUpgradePreview(ctx, &tg.PaymentsGetStarGiftUpgradePreviewRequest{
		GiftID: giftID,
	})
	if err != nil {
		return nil, fmt.Errorf("get gift upgrade preview: %w", err)
	}
	return types.ParseGiftUpgradePreview(result), nil
}

// GetTONBalance returns the logged-in user's TON balance, in whole TON.
func (c *PaymentMethods) GetTONBalance(ctx context.Context) (int64, error) {
	c.Log.Debugf("GetTONBalance")
	result, err := c.Raw().PaymentsGetStarsTransactions(ctx, &tg.PaymentsGetStarsTransactionsRequest{
		Peer: &tg.InputPeerSelf{},
		Ton:  true,
	})
	if err != nil {
		return 0, fmt.Errorf("get ton balance: %w", err)
	}
	amount := types.ParseStarAmount(result.Balance)
	if amount == nil {
		return 0, nil
	}
	return amount.Amount, nil
}

// SuggestBirthday suggests a birthday to a user.
func (c *UserMethods) SuggestBirthday(ctx context.Context, userID int64, birthday types.Birthday) error {
	c.Log.Debugf("SuggestBirthday user_id=%d", userID)
	user, err := resolveUserID(ctx, c.Client, userID)
	if err != nil {
		return fmt.Errorf("resolve user: %w", err)
	}
	if birthday.Month == 0 || birthday.Day == 0 {
		return ErrBirthdayRequired
	}
	_, err = c.Raw().UsersSuggestBirthday(ctx, &tg.UsersSuggestBirthdayRequest{
		ID:       user,
		Birthday: &tg.Birthday{Month: birthday.Month, Day: birthday.Day, Year: birthday.Year},
	})
	return err
}
