package telegram

import (
	"context"
	"errors"
	"testing"

	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/tg"
)

func giftPremiumForm(price int64) *tg.PaymentsPaymentFormStars {
	return &tg.PaymentsPaymentFormStars{
		FormID:  5,
		Invoice: &tg.Invoice{Currency: "XTR", Prices: []*tg.LabeledPrice{{Label: "Premium", Amount: price}}},
	}
}

func TestGiftPremiumWithStars(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	inv.setResult(tg.PaymentsGetPaymentFormTypeID, giftPremiumForm(2500))
	inv.setResult(tg.PaymentsSendStarsFormTypeID, &tg.PaymentsPaymentResult{Updates: &tg.Updates{
		Updates: []tg.UpdateClass{&tg.UpdateNewMessage{Message: &tg.Message{ID: 77}}},
		Users:   []tg.UserClass{},
		Chats:   []tg.ChatClass{},
	}})

	msg, err := c.GiftPremiumWithStars(context.Background(), 10, 3, "<b>Enjoy!</b>",
		&params.GiftPremium{ParseMode: params.ParseModeHTML})
	if err != nil {
		t.Fatalf("GiftPremiumWithStars() error: %v", err)
	}
	if msg == nil || msg.ID != 77 {
		t.Fatalf("message = %#v, want the sent gift message 77", msg)
	}

	// The same invoice is used to fetch the form and to pay it.
	var invoices []*tg.InputInvoicePremiumGiftStars
	for i := 0; i < 2; i++ {
		var invoiceClass tg.InputInvoiceClass
		switch req := inv.callAt(t, i).(type) {
		case *tg.PaymentsGetPaymentFormRequest:
			invoiceClass = req.Invoice
		case *tg.PaymentsSendStarsFormRequest:
			invoiceClass = req.Invoice
		default:
			t.Fatalf("call %d = %T, want a payment request", i, inv.callAt(t, i))
		}
		invoice, ok := invoiceClass.(*tg.InputInvoicePremiumGiftStars)
		if !ok {
			t.Fatalf("call %d invoice = %T, want InputInvoicePremiumGiftStars", i, invoiceClass)
		}
		invoices = append(invoices, invoice)
		user, ok := invoice.UserID.(*tg.InputUser)
		if !ok || user.UserID != 10 || invoice.Months != 3 {
			t.Errorf("call %d invoice = %#v, want 3 months for user 10", i, invoice)
		}
		if invoice.Message == nil || invoice.Message.Text != "Enjoy!" {
			t.Errorf("call %d message = %#v, want the parsed gift text", i, invoice.Message)
		}
		if entities := invoice.Message.Entities; len(entities) != 1 {
			t.Errorf("call %d entities = %#v, want the bold entity of the gift text", i, entities)
		}
	}
	if invoices[0] != invoices[1] {
		t.Error("the paid invoice differs from the one the form was fetched for")
	}
	form, ok := inv.callAt(t, 1).(*tg.PaymentsSendStarsFormRequest)
	if !ok || form.FormID != 5 {
		t.Errorf("send form request = %#v (%T), want form 5", inv.callAt(t, 1), inv.callAt(t, 1))
	}
}

func TestGiftPremiumWithStars_PriceCap(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	inv.setResult(tg.PaymentsGetPaymentFormTypeID, giftPremiumForm(2500))

	cap := int64(1000)
	_, err := c.GiftPremiumWithStars(context.Background(), 10, 3, "", &params.GiftPremium{StarCount: &cap})
	if !errors.Is(err, ErrStarCountExceeded) {
		t.Fatalf("GiftPremiumWithStars() error = %v, want ErrStarCountExceeded", err)
	}
	if inv.callCount() != 1 {
		t.Errorf("RPC calls = %d, want only the payment form fetched", inv.callCount())
	}

	// A cap at or above the price lets the purchase through.
	inv.setResult(tg.PaymentsSendStarsFormTypeID, &tg.PaymentsPaymentResult{Updates: &tg.Updates{
		Updates: []tg.UpdateClass{&tg.UpdateNewMessage{Message: &tg.Message{ID: 78}}},
		Users:   []tg.UserClass{},
		Chats:   []tg.ChatClass{},
	}})
	cap = 2500
	msg, err := c.GiftPremiumWithStars(context.Background(), 10, 3, "", &params.GiftPremium{StarCount: &cap})
	if err != nil {
		t.Fatalf("GiftPremiumWithStars(cap met) error: %v", err)
	}
	if msg == nil || msg.ID != 78 {
		t.Errorf("message = %#v, want the sent gift message 78", msg)
	}
	if inv.callCount() != 3 {
		t.Errorf("RPC calls = %d, want the form fetched and paid twice", inv.callCount())
	}
}

func TestGiftPremiumWithStars_NegativeCap(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})

	negative := int64(-1)
	_, err := c.GiftPremiumWithStars(context.Background(), 10, 3, "", &params.GiftPremium{StarCount: &negative})
	if !errors.Is(err, ErrInvalidStarCount) {
		t.Fatalf("GiftPremiumWithStars() error = %v, want ErrInvalidStarCount", err)
	}
	if inv.callCount() != 0 {
		t.Errorf("RPC calls = %d, want none", inv.callCount())
	}
}

func TestGiftPremiumWithStars_WithoutText(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	inv.setResult(tg.PaymentsGetPaymentFormTypeID, &tg.PaymentsPaymentForm{FormID: 9})
	// A verification-needed result carries no message.
	inv.setResult(tg.PaymentsSendStarsFormTypeID, &tg.PaymentsPaymentVerificationNeeded{})

	msg, err := c.GiftPremiumWithStars(context.Background(), 10, 12, "")
	if err != nil {
		t.Fatalf("GiftPremiumWithStars() error: %v", err)
	}
	if msg != nil {
		t.Errorf("message = %#v, want nil when the server sent no message", msg)
	}
	form, ok := inv.callAt(t, 0).(*tg.PaymentsGetPaymentFormRequest)
	if !ok {
		t.Fatalf("call 0 = %T, want PaymentsGetPaymentFormRequest", inv.callAt(t, 0))
	}
	invoice, ok := form.Invoice.(*tg.InputInvoicePremiumGiftStars)
	if !ok || invoice.Message != nil || invoice.Months != 12 {
		t.Errorf("invoice = %#v, want 12 months without a message", form.Invoice)
	}
	sent, ok := inv.callAt(t, 1).(*tg.PaymentsSendStarsFormRequest)
	if !ok || sent.FormID != 9 {
		t.Errorf("send form request = %#v (%T), want form 9", inv.callAt(t, 1), inv.callAt(t, 1))
	}
}
