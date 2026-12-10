package telegram

import (
	"context"
	"fmt"

	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// invokeBusiness sends a query on behalf of a business connection and returns
// the server's reply in the requested type.
func invokeBusiness[T tg.TLObject](ctx context.Context, c *Client, connectionID string, query tg.TLObject) (T, error) {
	var zero T
	if connectionID == "" {
		return zero, ErrBusinessConnIDRequired
	}
	result, err := c.Raw().InvokeWithBusinessConnection(ctx, &tg.InvokeWithBusinessConnectionRequest{
		ConnectionID: connectionID,
		Query:        query,
	})
	if err != nil {
		return zero, err
	}
	typed, ok := result.(T)
	if !ok {
		return zero, fmt.Errorf("business connection %s: unexpected result type %T", connectionID, result)
	}
	return typed, nil
}

// businessPeer resolves the user a business connection belongs to.
func (c *Client) businessPeer(ctx context.Context, connectionID string) (tg.InputPeerClass, error) {
	if connectionID == "" {
		return nil, ErrBusinessConnIDRequired
	}
	connection, err := c.GetBusinessConnection(ctx, connectionID)
	if err != nil {
		return nil, fmt.Errorf("get business connection: %w", err)
	}
	peer, err := resolvePeer(ctx, c, connection.UserID)
	if err != nil {
		return nil, fmt.Errorf("resolve business peer: %w", err)
	}
	return peer, nil
}

// DeleteBusinessMessages deletes messages in the chat of a business
// connection on the business user's behalf and returns how many were deleted.
func (c *BusinessMethods) DeleteBusinessMessages(ctx context.Context, connectionID string, messageIDs []int32) (int, error) {
	c.Log.Debugf("DeleteBusinessMessages connection=%s messages=%d", connectionID, len(messageIDs))
	if len(messageIDs) == 0 {
		return 0, ErrMessageIDsRequired
	}
	result, err := invokeBusiness[*tg.MessagesAffectedMessages](ctx, c.Client, connectionID, &tg.MessagesDeleteMessagesRequest{
		ID:     messageIDs,
		Revoke: true,
	})
	if err != nil {
		return 0, fmt.Errorf("delete business messages: %w", err)
	}
	return int(result.PTSCount), nil
}

// GetBusinessAccountGifts returns the gifts a business account received and
// kept, fetching as many pages as needed to reach the limit of opts (0 returns
// every gift).
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - connectionID: ID of the business connection to act through
//   - opts: optional filters, collection, sorting, pagination token and limit
//
// Returns the gifts and the pagination token of the page after the last one
// returned, empty once the listing is exhausted.
func (c *BusinessMethods) GetBusinessAccountGifts(ctx context.Context, connectionID string, opts ...*params.GetGifts) ([]*types.Gift, string, error) {
	c.Log.Debugf("GetBusinessAccountGifts connection=%s", connectionID)
	peer, err := c.businessPeer(ctx, connectionID)
	if err != nil {
		return nil, "", err
	}
	opt := params.GetOptDef(&params.GetGifts{}, opts...)
	total := absListingTotal(int(opt.Limit))
	size := int32(pageLimit(total, giftsPageSize))
	offset := opt.Offset
	gifts := make([]*types.Gift, 0)
	next := ""
	for {
		result, err := invokeBusiness[*tg.PaymentsSavedStarGifts](ctx, c.Client, connectionID, savedGiftsRequest(peer, opt, offset, size))
		if err != nil {
			return nil, "", fmt.Errorf("get business account gifts: %w", err)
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

// GetBusinessAccountStarBalance returns the Stars balance of the user behind
// a business connection.
func (c *BusinessMethods) GetBusinessAccountStarBalance(ctx context.Context, connectionID string) (int64, error) {
	c.Log.Debugf("GetBusinessAccountStarBalance connection=%s", connectionID)
	peer, err := c.businessPeer(ctx, connectionID)
	if err != nil {
		return 0, err
	}
	result, err := invokeBusiness[*tg.PaymentsStarsStatus](ctx, c.Client, connectionID, &tg.PaymentsGetStarsStatusRequest{
		Peer: peer,
	})
	if err != nil {
		return 0, fmt.Errorf("get business account star balance: %w", err)
	}
	if amount := types.ParseStarAmount(result.Balance); amount != nil {
		return amount.Amount, nil
	}
	return 0, nil
}

// TransferBusinessAccountStars transfers starCount Stars from the user behind
// a business connection to the logged-in bot.
func (c *BusinessMethods) TransferBusinessAccountStars(ctx context.Context, connectionID string, starCount int64) error {
	c.Log.Debugf("TransferBusinessAccountStars connection=%s stars=%d", connectionID, starCount)
	invoice := &tg.InputInvoiceBusinessBotTransferStars{
		Bot:   &tg.InputUserSelf{},
		Stars: starCount,
	}
	form, err := invokeBusiness[*tg.PaymentsPaymentForm](ctx, c.Client, connectionID, &tg.PaymentsGetPaymentFormRequest{
		Invoice: invoice,
	})
	if err != nil {
		return fmt.Errorf("get payment form: %w", err)
	}
	result, err := invokeBusiness[tg.PaymentResultClass](ctx, c.Client, connectionID, &tg.PaymentsSendStarsFormRequest{
		FormID:  form.FormID,
		Invoice: invoice,
	})
	if err != nil {
		return fmt.Errorf("send stars form: %w", err)
	}
	if verification, ok := result.(*tg.PaymentsPaymentVerificationNeeded); ok {
		return &PaymentVerificationNeededError{URL: verification.URL}
	}
	return nil
}
