package types

import (
	"testing"
	"time"

	"github.com/mtgo-labs/mtgo/tg"
)

func TestChatAndUserCarryTheirCommunity(t *testing.T) {
	pm := NewPeerMapFromClasses(
		[]tg.UserClass{&tg.User{ID: 10, FirstName: "Ann", LinkedCommunityID: 200}},
		[]tg.ChatClass{
			&tg.Channel{ID: 100, AccessHash: 5, Title: "Cats chat", LinkedCommunityID: 200},
			&tg.Community{ID: 200, AccessHash: 7, Title: "Cats", Creator: true},
		},
	)
	chat := ParseChatFromPeer(&tg.PeerChannel{ChannelID: 100}, pm)
	if chat == nil || chat.CommunityID != 200 || chat.Community == nil || chat.Community.Name != "Cats" {
		t.Fatalf("chat = %+v, community = %+v", chat, chat.Community)
	}
	if chat.Community.Status == nil || chat.Community.Status.Type != CommunityMemberStatusTypeCreator {
		t.Errorf("status = %+v, want the creator of the community", chat.Community.Status)
	}

	user := getUserFromPM(pm, 10)
	if user == nil || user.CommunityID != 200 || user.Community == nil || user.Community.Name != "Cats" {
		t.Fatalf("user = %+v, community = %+v", user, user.Community)
	}

	// A message names both: its sender and its chat carry the community.
	message := ParseMessage(&tg.Message{ID: 1, FromID: &tg.PeerUser{UserID: 10}, PeerID: &tg.PeerChannel{ChannelID: 100}, Message: "hi"}, pm)
	if message.Sender == nil || message.Sender.Community == nil || message.Chat == nil || message.Chat.Community == nil {
		t.Fatalf("sender = %+v, chat = %+v", message.Sender, message.Chat)
	}

	// A chat of a community the response does not carry keeps its ID only.
	if chat := ParseChatFromChat(&tg.Channel{ID: 101, LinkedCommunityID: 200}); chat.CommunityID != 200 || chat.Community != nil {
		t.Errorf("chat = %+v, community = %+v, want the ID without the community", chat, chat.Community)
	}
}

func TestCommunityServiceMessages(t *testing.T) {
	pm := NewPeerMapFromClasses(
		[]tg.UserClass{&tg.User{ID: 10, FirstName: "Ann"}},
		[]tg.ChatClass{&tg.Channel{ID: 100, AccessHash: 5, Title: "Cats chat"}, &tg.Community{ID: 200, Title: "Cats"}},
	)
	service := func(id int32, action tg.MessageActionClass) *Message {
		raw := &tg.MessageService{ID: id, PeerID: &tg.PeerChannel{ChannelID: 100}, Action: action}
		if message := ParseMessage(raw, pm); message != nil {
			return message
		}
		t.Fatalf("message %d did not parse", id)
		return nil
	}

	added := service(1, &tg.MessageActionChangeCommunity{CommunityID: 200})
	if added.CommunityChatAdded == nil || added.CommunityChatAdded.Community == nil || added.CommunityChatAdded.Community.Name != "Cats" {
		t.Fatalf("added = %+v", added.CommunityChatAdded)
	}
	if added.Service == nil || added.Service.Type != ServiceActionCommunityChatAdded {
		t.Errorf("service = %+v, want a community chat added action", added.Service)
	}

	removed := service(2, &tg.MessageActionChangeCommunity{})
	if removed.CommunityChatRemoved == nil || removed.CommunityChatAdded != nil {
		t.Fatalf("removed = %+v, added = %+v", removed.CommunityChatRemoved, removed.CommunityChatAdded)
	}
	if removed.Service == nil || removed.Service.Type != ServiceActionCommunityChatRemoved {
		t.Errorf("service = %+v, want a community chat removed action", removed.Service)
	}

	joined := service(3, &tg.MessageActionChatJoinedViaCommunity{CommunityID: 200})
	if joined.CommunityChatJoined == nil || joined.CommunityChatJoined.Community == nil {
		t.Fatalf("joined = %+v", joined.CommunityChatJoined)
	}
	if joined.Service == nil || joined.Service.Type != ServiceActionCommunityChatJoined {
		t.Errorf("service = %+v, want a community chat joined action", joined.Service)
	}
}

func TestJoinedByRequestServiceMessage(t *testing.T) {
	pm := NewPeerMapFromClasses([]tg.UserClass{&tg.User{ID: 10, FirstName: "Ann"}}, nil)
	message := ParseMessage(&tg.MessageService{
		ID:     4,
		FromID: &tg.PeerUser{UserID: 10},
		PeerID: &tg.PeerChat{ChatID: 100},
		Action: &tg.MessageActionChatJoinedByRequest{},
	}, pm)
	if message.Service == nil || message.Service.Type != ServiceActionGroupJoinedByRequest {
		t.Fatalf("service = %+v, want a joined by request action", message.Service)
	}
	if len(message.NewChatMembers) != 1 || message.NewChatMembers[0].ID != 10 || message.ChatJoinType != ChatJoinTypeByRequest {
		t.Fatalf("members = %+v, join type = %q", message.NewChatMembers, message.ChatJoinType)
	}
}

func TestWalletServiceMessages(t *testing.T) {
	pm := NewPeerMapFromClasses([]tg.UserClass{&tg.User{ID: 10, FirstName: "Ann"}}, nil)
	transfer := func(out bool, action *tg.MessageActionGramTransfer) *Message {
		message := ParseMessage(&tg.MessageService{
			ID: 1, Out: out, FromID: &tg.PeerUser{UserID: 10}, PeerID: &tg.PeerUser{UserID: 20}, Action: action,
		}, pm)
		if message == nil || message.TonWalletTransfer == nil {
			t.Fatalf("transfer did not parse: %+v", message)
		}
		return message
	}

	sent := transfer(true, &tg.MessageActionGramTransfer{Amount: 500, TransactionID: "abc", PeerAddress: "0:1", Comment: "tip"})
	if got := sent.TonWalletTransfer; got.Amount != "-500" || got.PeerAddress != "0:1" || got.Comment != "tip" || got.IsCommentEncrypted {
		t.Errorf("outgoing transfer = %+v", got)
	}
	if got := sent.TonWalletTransfer; got.Sender == nil || got.Sender.ID != 10 || got.Link() != "https://tonviewer.com/transaction/abc" {
		t.Errorf("sender = %+v, link = %q", got.Sender, got.Link())
	}
	if sent.Service == nil || sent.Service.Type != ServiceActionGiftedGrams {
		t.Errorf("service = %+v, want a gifted grams action", sent.Service)
	}

	received := transfer(false, &tg.MessageActionGramTransfer{Amount: 500})
	if got := received.TonWalletTransfer; got.Amount != "500" || got.Link() != "" {
		t.Errorf("incoming transfer = %+v, want a positive amount and no link", got)
	}
	sealed := transfer(true, &tg.MessageActionGramTransfer{Amount: 1, Comment: "secret", CommentEncrypted: true})
	if got := sealed.TonWalletTransfer; got.Comment != "" || !got.IsCommentEncrypted {
		t.Errorf("encrypted transfer = %+v, want no readable comment", got)
	}

	request := func(action *tg.MessageActionWalletTonConnectRequest) *TonConnectRequest {
		message := ParseMessage(&tg.MessageService{ID: 2, PeerID: &tg.PeerUser{UserID: 20}, Action: action}, pm)
		if message == nil || message.TonConnectRequest == nil {
			t.Fatalf("request did not parse: %+v", message)
		}
		if message.Service == nil || message.Service.Type != ServiceActionTonConnectRequest {
			t.Errorf("service = %+v, want a TON Connect request action", message.Service)
		}
		return message.TonConnectRequest
	}
	pending := request(&tg.MessageActionWalletTonConnectRequest{SessionID: 5, Expires: 1700000000, DappName: "dapp", Topic: "send"})
	if pending.State == nil || pending.State.Type != TonConnectRequestStatePending || !pending.State.ExpirationDate.Equal(time.Unix(1700000000, 0)) {
		t.Errorf("pending = %+v", pending)
	}
	if pending.SessionID != 5 || pending.DappName != "dapp" || pending.Topic != "send" {
		t.Errorf("request = %+v", pending)
	}
	if got := request(&tg.MessageActionWalletTonConnectRequest{Accepted: true}); got.State.Type != TonConnectRequestStateAccepted || !got.State.ExpirationDate.IsZero() {
		t.Errorf("accepted = %+v", got)
	}
	if got := request(&tg.MessageActionWalletTonConnectRequest{Declined: true}); got.State.Type != TonConnectRequestStateRejected {
		t.Errorf("declined = %+v, got state %q", got, got.State.Type)
	}

	waived := ParseMessage(&tg.MessageService{ID: 3, PeerID: &tg.PeerUser{UserID: 20}, Action: &tg.MessageActionNoPaidMessagesTokenUsed{}}, pm)
	if waived.PaidMessagesWaived == nil || waived.Service == nil || waived.Service.Type != ServiceActionPaidMessagesWaived {
		t.Fatalf("waived = %+v, service = %+v", waived.PaidMessagesWaived, waived.Service)
	}
}

func TestEnrichChatFullFillsShareThemeAndWalletCard(t *testing.T) {
	channel := &Chat{ID: -1000000000100}
	EnrichChatFull(channel, &tg.ChannelFull{
		ShareTheme: &tg.ShareThemeEmojiBackdrop{BackdropID: 3, Emojis: []tg.ReactionClass{&tg.ReactionEmoji{Emoticon: "😀"}}},
	})
	if theme := channel.ShareTheme; theme == nil || theme.Type != ChatShareThemeTypeEmoji || theme.BackgroundBackdropID != 3 ||
		len(theme.Emojis) != 1 || theme.Emojis[0].Emoji != "😀" {
		t.Fatalf("channel share theme = %+v", theme)
	}

	user := &Chat{ID: 10}
	EnrichChatFull(user, &tg.UserFull{
		ShareTheme: &tg.ShareThemeGift{Stargift: &tg.StarGift{ID: 9, Title: "Candle", Stars: 100}},
		WalletCard: &tg.WalletCard{
			Address: "0:wallet",
			Balance: 42,
			Stickers: []*tg.WalletCardSticker{{
				Coordinates: &tg.MediaAreaCoordinates{X: 0.1, Y: 0.2, W: 0.3, H: 0.4, Rotation: 15},
				Nft: &tg.WalletNftItem{
					Address: "0:nft", Index: "7", Name: "Candle #7",
					Attributes: []*tg.WalletNftAttribute{{TraitType: "model", Value: "candle"}},
				},
			}},
			BgNftItem: &tg.WalletNftItem{Address: "0:bg"},
		},
	})
	if theme := user.ShareTheme; theme == nil || theme.Type != ChatShareThemeTypeUniqueGift || theme.Gift == nil || theme.Gift.Title != "Candle" {
		t.Fatalf("user share theme = %+v, gift = %+v", theme, theme.Gift)
	}
	card := user.TonWalletCard
	if card == nil || card.Address != "0:wallet" || card.Amount != "42" || card.BackgroundNFTAddress != "0:bg" || len(card.Stickers) != 1 {
		t.Fatalf("wallet card = %+v", card)
	}
	sticker := card.Stickers[0]
	if sticker.Position == nil || sticker.Position.X != 0.1 || sticker.Position.Height != 0.4 || sticker.Position.Rotation != 15 {
		t.Errorf("sticker position = %+v", sticker.Position)
	}
	if sticker.Nft == nil || sticker.Nft.Address != "0:nft" || sticker.Nft.Index != "7" || len(sticker.Nft.Attributes) != 1 ||
		sticker.Nft.Attributes[0].TraitType != "model" || sticker.Nft.Attributes[0].Value != "candle" {
		t.Errorf("sticker nft = %+v", sticker.Nft)
	}

	// A full info without a theme or a card leaves the chat without them.
	plain := &Chat{ID: 11}
	EnrichChatFull(plain, &tg.UserFull{})
	EnrichChatFull(plain, &tg.ChannelFull{})
	if plain.ShareTheme != nil || plain.TonWalletCard != nil {
		t.Errorf("share theme = %+v, wallet card = %+v, want none", plain.ShareTheme, plain.TonWalletCard)
	}
}
