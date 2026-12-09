package telegram

import (
	"testing"

	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

func TestFilters_MessagePayloads(t *testing.T) {
	cases := []struct {
		name   string
		filter Filter
		ctx    *Context
		want   bool
	}{
		{"GiftCode present", GiftCode, mkCtx(&types.Message{PremiumGiftCode: &types.PremiumGiftCode{}}), true},
		{"GiftCode absent", GiftCode, mkCtx(&types.Message{Text: "hi"}), false},
		{"GiftCode nil message", GiftCode, &Context{}, false},

		{"Gift present", Gift, mkCtx(&types.Message{Gift: &types.Gift{}}), true},
		{"Gift absent", Gift, mkCtx(&types.Message{Text: "hi"}), false},
		{"Gift nil message", Gift, &Context{}, false},

		{"UsersShared present", UsersShared, mkCtx(&types.Message{UsersShared: &types.UsersShared{}}), true},
		{"UsersShared absent", UsersShared, mkCtx(&types.Message{ChatShared: &types.ChatShared{}}), false},
		{"UsersShared nil message", UsersShared, &Context{}, false},

		{"ChatShared present", ChatShared, mkCtx(&types.Message{ChatShared: &types.ChatShared{}}), true},
		{"ChatShared absent", ChatShared, mkCtx(&types.Message{UsersShared: &types.UsersShared{}}), false},
		{"ChatShared nil message", ChatShared, &Context{}, false},

		{"Quote present", Quote, mkCtx(&types.Message{Quote: &types.TextQuote{Text: "this"}}), true},
		{"Quote absent", Quote, mkCtx(&types.Message{ReplyToMessageID: 5}), false},
		{"Quote nil message", Quote, &Context{}, false},

		{"Ephemeral present", Ephemeral, mkCtx(&types.Message{EphemeralMessageID: 77}), true},
		{"Ephemeral regular message", Ephemeral, mkCtx(&types.Message{ID: 77}), false},
		{"Ephemeral nil message", Ephemeral, &Context{}, false},

		{"Scheduled message", Scheduled, mkCtx(&types.Message{Scheduled: true}), true},
		{"Scheduled sent message", Scheduled, mkCtx(&types.Message{ID: 5}), false},
		{"Scheduled nil message", Scheduled, &Context{}, false},

		{"FromScheduled message", FromScheduled, mkCtx(&types.Message{FromScheduled: true}), true},
		{"FromScheduled plain message", FromScheduled, mkCtx(&types.Message{ID: 5}), false},
		{"FromScheduled nil message", FromScheduled, &Context{}, false},

		{"Admin in an administered chat", Admin, mkCtx(&types.Message{Chat: &types.Chat{IsAdmin: true}}), true},
		{"Admin in another chat", Admin, mkCtx(&types.Message{Chat: &types.Chat{}}), false},
		{"Admin chat unknown", Admin, mkCtx(&types.Message{}), false},
		{"Admin nil message", Admin, &Context{}, false},
		{
			"Admin callback in an administered chat", Admin,
			&Context{CallbackQuery: &types.CallbackQuery{Chat: &types.Chat{IsAdmin: true}}}, true,
		},
		{
			"Admin callback in another chat", Admin,
			&Context{CallbackQuery: &types.CallbackQuery{Chat: &types.Chat{}}}, false,
		},
		{"Admin callback chat unknown", Admin, &Context{CallbackQuery: &types.CallbackQuery{}}, false},
	}
	for _, test := range cases {
		if got := test.filter(test.ctx); got != test.want {
			t.Errorf("%s(%v) = %v, want %v", test.name, test.ctx, got, test.want)
		}
	}
}

func TestFilters_GiftOffers(t *testing.T) {
	pending := mkCtx(&types.Message{UpgradedGiftPurchaseOffer: &types.UpgradedGiftPurchaseOffer{State: types.GiftPurchaseOfferStatePending}})
	accepted := mkCtx(&types.Message{UpgradedGiftPurchaseOffer: &types.UpgradedGiftPurchaseOffer{State: types.GiftPurchaseOfferStateAccepted}})
	rejected := mkCtx(&types.Message{UpgradedGiftPurchaseOffer: &types.UpgradedGiftPurchaseOffer{State: types.GiftPurchaseOfferStateRejected}})
	rejectedNotice := mkCtx(&types.Message{UpgradedGiftPurchaseOfferRejected: &types.UpgradedGiftPurchaseOfferRejected{}})
	plain := mkCtx(&types.Message{Text: "hi"})

	checks := []struct {
		name    string
		filter  Filter
		matches []*Context
		misses  []*Context
	}{
		{
			"GiftOffer", GiftOffer,
			[]*Context{pending},
			[]*Context{accepted, rejected, rejectedNotice, plain, {}},
		},
		{
			"GiftOfferAccepted", GiftOfferAccepted,
			[]*Context{accepted},
			[]*Context{pending, rejected, rejectedNotice, plain, {}},
		},
		{
			"GiftOfferRejected", GiftOfferRejected,
			[]*Context{rejected, rejectedNotice},
			[]*Context{pending, accepted, plain, {}},
		},
	}
	for _, check := range checks {
		for _, ctx := range check.matches {
			if !check.filter(ctx) {
				t.Errorf("%s did not match an offer in state %q", check.name, ctx.Message.UpgradedGiftPurchaseOffer.State)
			}
		}
		for _, ctx := range check.misses {
			if check.filter(ctx) {
				t.Errorf("%s matched a message without a fitting offer: %+v", check.name, ctx.Message)
			}
		}
	}
}

func TestClientToUpdateRoutesScheduledMessages(t *testing.T) {
	c, _ := NewClient(1, "hash", nil)
	// Like for a live update, the peer map and the chats come from the same
	// objects.
	rawChats := []tg.ChatClass{&tg.Channel{ID: 100, AccessHash: 7, Title: "Forum", AdminRights: &tg.ChatAdminRights{}}}
	chats := buildChatMap(rawChats)
	pm := types.NewPeerMapFromClasses(nil, rawChats)

	upd := c.toUpdate(&tg.UpdateNewScheduledMessage{
		Message: &tg.Message{ID: 5, Message: "later", PeerID: &tg.PeerChannel{ChannelID: 100}},
	}, buildUserMap(nil), chats, pm)
	if upd.Message == nil || !upd.Message.Scheduled {
		t.Fatalf("Message = %+v, want a scheduled message", upd.Message)
	}
	if upd.Message.FromScheduled {
		t.Error("FromScheduled = true, want false for a message still in the schedule")
	}
	// The chat of the message is the one the update carries, admin rights included.
	if upd.Message.Chat == nil || !upd.Message.Chat.IsAdmin {
		t.Errorf("Chat = %+v, want the administered channel of the update", upd.Message.Chat)
	}
	if !Admin(&Context{Message: upd.Message}) || !Scheduled(&Context{Message: upd.Message}) {
		t.Error("the scheduled message must match the Admin and Scheduled filters")
	}

	// A message that went out on its own carries the flag of its origin.
	sent := types.ParseMessage(&tg.Message{ID: 6, Message: "now", FromScheduled: true}, pm)
	if sent == nil || !sent.FromScheduled || sent.Scheduled {
		t.Fatalf("sent message = %+v, want FromScheduled alone", sent)
	}
	if !FromScheduled(&Context{Message: sent}) {
		t.Error("FromScheduled did not match a message sent from the schedule")
	}
}

func TestClientToUpdateFillsCallbackQueryChat(t *testing.T) {
	c, _ := NewClient(1, "hash", nil)
	// The update carries the channel as a chat and the user who pressed the
	// button as a user, not as a chat.
	chats := buildChatMap([]tg.ChatClass{&tg.Channel{ID: 100, AccessHash: 7, Title: "Chan", AdminRights: &tg.ChatAdminRights{}}})
	users := buildUserMap([]tg.UserClass{&tg.User{ID: 10, FirstName: "Ann"}})

	upd := c.toUpdate(&tg.UpdateBotCallbackQuery{
		QueryID: 1, UserID: 10, MsgID: 5, Peer: &tg.PeerChannel{ChannelID: 100}, Data: []byte("x"),
	}, users, chats, types.NewPeerMapFromClasses(nil, nil))
	if upd.CallbackQuery == nil || upd.CallbackQuery.Chat == nil || !upd.CallbackQuery.Chat.IsAdmin {
		t.Fatalf("CallbackQuery = %+v, want the administered channel as its chat", upd.CallbackQuery)
	}
	if !Admin(&Context{CallbackQuery: upd.CallbackQuery}) {
		t.Error("Admin did not match a callback query pressed in an administered chat")
	}

	// A private chat, which the update names by its user alone, is left out.
	upd = c.toUpdate(&tg.UpdateBotCallbackQuery{
		QueryID: 2, UserID: 10, MsgID: 6, Peer: &tg.PeerUser{UserID: 10}, Data: []byte("x"),
	}, users, chats, types.NewPeerMapFromClasses(nil, nil))
	if upd.CallbackQuery == nil || upd.CallbackQuery.Chat != nil {
		t.Fatalf("CallbackQuery = %+v, want no chat for a private chat", upd.CallbackQuery)
	}
	if Admin(&Context{CallbackQuery: upd.CallbackQuery}) {
		t.Error("Admin matched a callback query whose chat is unknown")
	}
}
