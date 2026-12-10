package types

import (
	"strconv"
	"time"

	"github.com/mtgo-labs/mtgo/tg"
)

// TonWalletTransfer is a service message about a transfer made with a TON
// wallet.
type TonWalletTransfer struct {
	// Sender is the user who made the transfer.
	Sender *User
	// TransactionID is the identifier of the transaction in the TON
	// blockchain. It is empty while the transfer has not been sent yet.
	TransactionID string
	// PeerAddress is the TON blockchain address of the other party.
	PeerAddress string
	// Amount is the transferred amount in the smallest units of the
	// cryptocurrency, as a decimal number. It is negative for outgoing
	// transfers.
	Amount string
	// Comment is the comment attached to the transfer. It is empty when the
	// comment is encrypted.
	Comment string
	// IsCommentEncrypted tells that the transfer carries an encrypted comment.
	IsCommentEncrypted bool
}

// Link returns a link to view the transaction in a TON blockchain explorer.
// It is empty when the transfer has no transaction yet.
func (t *TonWalletTransfer) Link() string {
	if t == nil || t.TransactionID == "" {
		return ""
	}
	return "https://tonviewer.com/transaction/" + t.TransactionID
}

// TonConnectRequestStateType identifies the state of a TON Connect request.
type TonConnectRequestStateType string

const (
	// TonConnectRequestStatePending is a request waiting to be accepted or
	// rejected.
	TonConnectRequestStatePending TonConnectRequestStateType = "pending"
	// TonConnectRequestStateAccepted is a request that was accepted.
	TonConnectRequestStateAccepted TonConnectRequestStateType = "accepted"
	// TonConnectRequestStateRejected is a request that was rejected.
	TonConnectRequestStateRejected TonConnectRequestStateType = "rejected"
)

// String returns the string representation of the state type.
func (s TonConnectRequestStateType) String() string { return string(s) }

// TonConnectRequestState is the state of a request received from a dApp
// through TON Connect.
type TonConnectRequestState struct {
	// Type tells whether the request is pending, accepted or rejected.
	Type TonConnectRequestStateType
	// ExpirationDate is the date when a pending request expires or has
	// expired. It is the zero time for settled requests.
	ExpirationDate time.Time
}

// TonConnectRequest is a service message about a request received from a dApp
// through TON Connect.
type TonConnectRequest struct {
	// SessionID is the identifier of the TON Connect session.
	SessionID int64
	// State is the state of the request.
	State *TonConnectRequestState
	// DappName is the name of the dApp, when known.
	DappName string
	// Topic is the topic of the request, when known.
	Topic string
	// TraceID identifies the request for tracing, when known.
	TraceID string
}

// PaidMessagesWaived is a service message about the sender of the message
// using a link of the other user, which allows sending messages to that user
// without paying Telegram Stars.
type PaidMessagesWaived struct{}

// parseTonWalletTransfer converts a wallet transfer action into a
// TonWalletTransfer. senderID is the user who made the transfer, or 0 when
// the message does not name them; outgoing negates the amount.
func parseTonWalletTransfer(action *tg.MessageActionGramTransfer, senderID int64, outgoing bool, pm *PeerMap) *TonWalletTransfer {
	amount := action.Amount
	if outgoing && amount > 0 {
		amount = -amount
	}
	transfer := &TonWalletTransfer{
		TransactionID:      action.TransactionID,
		PeerAddress:        action.PeerAddress,
		Amount:             strconv.FormatInt(amount, 10),
		IsCommentEncrypted: action.CommentEncrypted,
	}
	if !action.CommentEncrypted {
		transfer.Comment = action.Comment
	}
	if senderID > 0 {
		transfer.Sender = userFromID(senderID, pm)
	}
	return transfer
}

// ParseTonConnectRequest converts a TON Connect request action into a
// TonConnectRequest.
func ParseTonConnectRequest(action *tg.MessageActionWalletTonConnectRequest) *TonConnectRequest {
	if action == nil {
		return nil
	}
	state := &TonConnectRequestState{Type: TonConnectRequestStatePending}
	switch {
	case action.Accepted:
		state.Type = TonConnectRequestStateAccepted
	case action.Declined:
		state.Type = TonConnectRequestStateRejected
	default:
		state.ExpirationDate = time.Unix(int64(action.Expires), 0).UTC()
	}
	return &TonConnectRequest{
		SessionID: action.SessionID,
		State:     state,
		DappName:  action.DappName,
		Topic:     action.Topic,
		TraceID:   action.TraceID,
	}
}
