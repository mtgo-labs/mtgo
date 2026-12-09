package telegram

import (
	"errors"
	"testing"

	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/tg"
)

// mockBusinessConnection makes GetBusinessConnection resolve to user 10.
func mockBusinessConnection(t *testing.T, c *Client, inv *mockMessagesInvoker) {
	t.Helper()
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	inv.setResult(tg.AccountGetBotBusinessConnectionTypeID, &tg.Updates{
		Updates: []tg.UpdateClass{&tg.UpdateBotBusinessConnect{
			Connection: &tg.BotBusinessConnection{ConnectionID: "conn", UserID: 10},
		}},
	})
}

func businessQuery(t testing.TB, inv *mockMessagesInvoker) tg.TLObject {
	t.Helper()
	wrapper, ok := inv.lastCall().(*tg.InvokeWithBusinessConnectionRequest)
	if !ok || wrapper.ConnectionID != "conn" {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	return wrapper.Query
}

func TestDeleteBusinessMessages(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResult(tg.InvokeWithBusinessConnectionTypeID, &tg.MessagesAffectedMessages{PTSCount: 2})

	deleted, err := c.DeleteBusinessMessages(t.Context(), "conn", []int32{5, 6})
	if err != nil || deleted != 2 {
		t.Fatalf("DeleteBusinessMessages = %d, %v", deleted, err)
	}
	query, ok := businessQuery(t, inv).(*tg.MessagesDeleteMessagesRequest)
	if !ok || !query.Revoke || len(query.ID) != 2 {
		t.Fatalf("query = %#v", query)
	}
	if _, err := c.DeleteBusinessMessages(t.Context(), "conn", nil); !errors.Is(err, ErrMessageIDsRequired) {
		t.Fatalf("DeleteBusinessMessages without IDs = %v", err)
	}
	if _, err := c.DeleteBusinessMessages(t.Context(), "", []int32{5}); !errors.Is(err, ErrBusinessConnIDRequired) {
		t.Fatalf("DeleteBusinessMessages without a connection = %v", err)
	}
}

func TestGetBusinessAccountGifts(t *testing.T) {
	c, inv := newClientWithQueue(t,
		savedGiftsPage(),
		&tg.PaymentsSavedStarGifts{Count: 0, Gifts: nil, Users: []tg.UserClass{}},
	)
	mockBusinessConnection(t, c, inv.mockMessagesInvoker)

	gifts, next, err := c.GetBusinessAccountGifts(t.Context(), "conn", &params.GetGifts{Limit: 50})
	if err != nil {
		t.Fatalf("GetBusinessAccountGifts: %v", err)
	}
	if len(gifts) != 1 || gifts[0].ID != 9 || next != "next" {
		t.Fatalf("gifts = %+v next = %q", gifts, next)
	}
	query, ok := businessQuery(t, inv.mockMessagesInvoker).(*tg.PaymentsGetSavedStarGiftsRequest)
	if !ok || query.Limit != 50 {
		t.Fatalf("query = %#v", query)
	}
	if peer, ok := query.Peer.(*tg.InputPeerUser); !ok || peer.UserID != 10 {
		t.Fatalf("peer = %#v", query.Peer)
	}
	second, ok := inv.callAt(t, 2).(*tg.InvokeWithBusinessConnectionRequest)
	if !ok || second.Query.(*tg.PaymentsGetSavedStarGiftsRequest).Offset != "next" {
		t.Fatalf("second page request = %#v, want offset next", inv.callAt(t, 2))
	}
}

func TestGetBusinessAccountStarBalance(t *testing.T) {
	c, inv := newClientWithMock(t)
	mockBusinessConnection(t, c, inv)
	inv.setResult(tg.InvokeWithBusinessConnectionTypeID, &tg.PaymentsStarsStatus{Balance: &tg.StarsAmount{Amount: 42}})

	balance, err := c.GetBusinessAccountStarBalance(t.Context(), "conn")
	if err != nil || balance != 42 {
		t.Fatalf("GetBusinessAccountStarBalance = %d, %v", balance, err)
	}
	if _, ok := businessQuery(t, inv).(*tg.PaymentsGetStarsStatusRequest); !ok {
		t.Fatalf("query = %#v", inv.lastCall())
	}
}

func TestTransferBusinessAccountStars(t *testing.T) {
	c, _ := newClientWithMock(t)
	// Both queries travel through the same wrapper, so the script answers the
	// payment form request, the completed transfer, and a verification.
	form := &tg.PaymentsPaymentForm{FormID: 5}
	paged := &pagedInvoker{Invoker: newMockMessagesInvoker(t), pages: []tg.TLObject{
		form,
		&tg.PaymentsPaymentResult{Updates: &tg.Updates{}},
		form,
		&tg.PaymentsPaymentVerificationNeeded{URL: "https://pay"},
	}}
	c.testInvoker = paged

	if err := c.TransferBusinessAccountStars(t.Context(), "conn", 100); err != nil {
		t.Fatalf("TransferBusinessAccountStars: %v", err)
	}
	var verification *PaymentVerificationNeededError
	err := c.TransferBusinessAccountStars(t.Context(), "conn", 100)
	if !errors.As(err, &verification) || verification.URL != "https://pay" {
		t.Fatalf("TransferBusinessAccountStars = %v", err)
	}
	wrapper, ok := paged.inputs[1].(*tg.InvokeWithBusinessConnectionRequest)
	if !ok || wrapper.ConnectionID != "conn" {
		t.Fatalf("request = %#v", paged.inputs[1])
	}
	invoice, ok := wrapper.Query.(*tg.PaymentsSendStarsFormRequest)
	if !ok || invoice.FormID != 5 {
		t.Fatalf("query = %#v", wrapper.Query)
	}
	transfer, ok := invoice.Invoice.(*tg.InputInvoiceBusinessBotTransferStars)
	if !ok || transfer.Stars != 100 {
		t.Fatalf("invoice = %#v", invoice.Invoice)
	}
	if _, self := transfer.Bot.(*tg.InputUserSelf); !self {
		t.Fatalf("bot = %#v", transfer.Bot)
	}
}
