package telegram

import (
	"context"
	"fmt"

	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// GiftPremiumWithStars buys a Telegram Premium subscription of months months
// for another user, paid in Telegram Stars, and returns the sent gift
// message. text is an optional message to send along with the gift.
//
// opts.StarCount, when set, bounds the price: the gift is not bought when the
// server asks for more Stars than that.
//
// Returns an error if:
//   - the user cannot be resolved
//   - the price exceeds opts.StarCount
//   - the payment form cannot be fetched or paid
//
// Example:
//
//	msg, err := client.GiftPremiumWithStars(ctx, userID, 3, "Enjoy!")
//	if err != nil {
//		log.Fatal(err)
//	}
//	fmt.Println("Gifted Premium:", msg.ID)
func (c *PaymentMethods) GiftPremiumWithStars(ctx context.Context, userID int64, months int32, text string, opts ...*params.GiftPremium) (*types.Message, error) {
	c.Log.Debugf("GiftPremiumWithStars user_id=%d months=%d", userID, months)
	opt := params.GetOptDef(&params.GiftPremium{}, opts...)
	if opt.StarCount != nil && *opt.StarCount < 0 {
		return nil, fmt.Errorf("gift premium: %w", ErrInvalidStarCount)
	}
	user, err := resolveUserID(ctx, c.Client, userID)
	if err != nil {
		return nil, fmt.Errorf("resolve user: %w", err)
	}

	invoice := &tg.InputInvoicePremiumGiftStars{
		UserID: user,
		Months: months,
	}
	if text != "" {
		message, entities, err := c.parseText(text, opt.ParseMode)
		if err != nil {
			return nil, fmt.Errorf("parse text: %w", err)
		}
		if len(opt.Entities) > 0 {
			entities = opt.Entities
		}
		invoice.Message = &tg.TextWithEntities{Text: message, Entities: entities}
	}

	form, err := c.Raw().PaymentsGetPaymentForm(ctx, &tg.PaymentsGetPaymentFormRequest{
		Invoice: invoice,
	})
	if err != nil {
		return nil, fmt.Errorf("get payment form: %w", err)
	}
	formID, price, err := starsPaymentForm(form)
	if err != nil {
		return nil, fmt.Errorf("gift premium: %w", err)
	}
	if opt.StarCount != nil && price > *opt.StarCount {
		return nil, fmt.Errorf("gift premium: %w", ErrStarCountExceeded)
	}
	return c.payForUpdates(ctx, formID, invoice)
}

// starsPaymentForm returns the ID and the total Telegram Stars price of a
// payment form.
func starsPaymentForm(form tg.PaymentFormClass) (int64, int64, error) {
	var formID int64
	var invoice *tg.Invoice
	switch f := form.(type) {
	case *tg.PaymentsPaymentForm:
		formID, invoice = f.FormID, f.Invoice
	case *tg.PaymentsPaymentFormStars:
		formID, invoice = f.FormID, f.Invoice
	default:
		return 0, 0, fmt.Errorf("unexpected payment form type %T", form)
	}
	var total int64
	if invoice != nil {
		for _, price := range invoice.Prices {
			if price != nil {
				total += price.Amount
			}
		}
	}
	return formID, total, nil
}
