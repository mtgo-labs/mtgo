package telegram

import (
	"github.com/mtgo-labs/mtgo/telegram/types"
)

// The filters of this file complete the message filters: they tell apart
// the messages that carry a gift, a quote or shared peers, the ones that are
// scheduled or ephemeral, and the chats the logged-in user administers.

// GiftCode matches messages carrying a code that grants a Telegram Premium
// subscription.
//
// Example:
//
//	client.OnMessage(func(ctx *telegram.Context) {
//	    log.Print("premium gift code received")
//	}, telegram.GiftCode)
var GiftCode Filter = func(ctx *Context) bool {
	return ctx.Message != nil && ctx.Message.PremiumGiftCode != nil
}

// Gift matches messages carrying a gift, upgraded or not.
//
// Example:
//
//	client.OnMessage(func(ctx *telegram.Context) {
//	    log.Print("gift received")
//	}, telegram.Gift)
var Gift Filter = func(ctx *Context) bool {
	return ctx.Message != nil && ctx.Message.Gift != nil
}

// UsersShared matches service messages for users shared from a keyboard
// button that asks for peers. The shared users are in Message.UsersShared.
//
// Example:
//
//	client.OnMessage(func(ctx *telegram.Context) {
//	    log.Print("users shared")
//	}, telegram.UsersShared)
var UsersShared Filter = func(ctx *Context) bool {
	return ctx.Message != nil && ctx.Message.UsersShared != nil
}

// ChatShared matches service messages for a chat shared from a keyboard
// button that asks for peers. The shared chat is in Message.ChatShared.
//
// Example:
//
//	client.OnMessage(func(ctx *telegram.Context) {
//	    log.Print("chat shared")
//	}, telegram.ChatShared)
var ChatShared Filter = func(ctx *Context) bool {
	return ctx.Message != nil && ctx.Message.ChatShared != nil
}

// Quote matches messages that reply to a quoted part of another message.
// The quote is in Message.Quote.
//
// Example:
//
//	client.OnMessage(func(ctx *telegram.Context) {
//	    log.Printf("quoted: %s", ctx.Message.Quote.Text)
//	}, telegram.Quote)
var Quote Filter = func(ctx *Context) bool {
	return ctx.Message != nil && ctx.Message.Quote != nil
}

// Admin matches updates of a chat the logged-in user has administrator
// rights in: messages of the chat, and callback queries pressed in it.
//
// Example:
//
//	client.OnMessage(func(ctx *telegram.Context) {
//	    log.Print("message in a chat I admin")
//	}, telegram.Admin)
var Admin Filter = func(ctx *Context) bool {
	switch {
	case ctx.Message != nil:
		return ctx.Message.Chat != nil && ctx.Message.Chat.IsAdmin
	case ctx.CallbackQuery != nil:
		return ctx.CallbackQuery.Chat != nil && ctx.CallbackQuery.Chat.IsAdmin
	}
	return false
}

// Scheduled matches messages that are scheduled and not sent yet.
//
// Example:
//
//	client.OnMessage(func(ctx *telegram.Context) {
//	    log.Print("a message was scheduled")
//	}, telegram.Scheduled)
var Scheduled Filter = func(ctx *Context) bool {
	return ctx.Message != nil && ctx.Message.Scheduled
}

// FromScheduled matches messages that were sent on their own after being
// scheduled.
//
// Example:
//
//	client.OnMessage(func(ctx *telegram.Context) {
//	    log.Print("a scheduled message went out")
//	}, telegram.FromScheduled)
var FromScheduled Filter = func(ctx *Context) bool {
	return ctx.Message != nil && ctx.Message.FromScheduled
}

// GiftOffer matches service messages for an offer to buy an upgraded gift
// that is waiting for an answer. The offer is in
// Message.UpgradedGiftPurchaseOffer.
//
// Example:
//
//	client.OnMessage(func(ctx *telegram.Context) {
//	    log.Print("gift offer received")
//	}, telegram.GiftOffer)
var GiftOffer Filter = func(ctx *Context) bool {
	return giftOfferInState(ctx, types.GiftPurchaseOfferStatePending)
}

// GiftOfferAccepted matches service messages for an offer to buy an upgraded
// gift that was accepted.
//
// Example:
//
//	client.OnMessage(func(ctx *telegram.Context) {
//	    log.Print("gift offer accepted")
//	}, telegram.GiftOfferAccepted)
var GiftOfferAccepted Filter = func(ctx *Context) bool {
	return giftOfferInState(ctx, types.GiftPurchaseOfferStateAccepted)
}

// GiftOfferRejected matches service messages for an offer to buy an upgraded
// gift that was rejected.
//
// Example:
//
//	client.OnMessage(func(ctx *telegram.Context) {
//	    log.Print("gift offer rejected")
//	}, telegram.GiftOfferRejected)
var GiftOfferRejected Filter = func(ctx *Context) bool {
	if ctx.Message != nil && ctx.Message.UpgradedGiftPurchaseOfferRejected != nil {
		return true
	}
	return giftOfferInState(ctx, types.GiftPurchaseOfferStateRejected)
}

// Ephemeral matches ephemeral messages, which are shown to one user in place
// of a widget message instead of landing in the chat history.
//
// Example:
//
//	client.OnMessage(func(ctx *telegram.Context) {
//	    log.Print("ephemeral message received")
//	}, telegram.Ephemeral)
var Ephemeral Filter = func(ctx *Context) bool {
	return ctx.Message != nil && ctx.Message.EphemeralMessageID != 0
}

// giftOfferInState reports whether the message carries a gift purchase offer
// in the given state.
func giftOfferInState(ctx *Context, state types.GiftPurchaseOfferState) bool {
	return ctx.Message != nil && ctx.Message.UpgradedGiftPurchaseOffer != nil &&
		ctx.Message.UpgradedGiftPurchaseOffer.State == state
}
