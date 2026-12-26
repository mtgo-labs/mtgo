package telegram

import (
	"testing"

	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// TestFiltersOnParsedMessages runs filters on messages parsed from the form
// Telegram sends, instead of on hand-built types.Message values.
func TestFiltersOnParsedMessages(t *testing.T) {
	group := &tg.PeerChannel{ChannelID: 100}
	media := func(m tg.MessageMediaClass, caption string) *tg.Message {
		return &tg.Message{PeerID: group, Media: m, Message: caption}
	}
	photo := &tg.MessageMediaPhoto{Photo: &tg.Photo{ID: 1}}
	document := func(mime string, attrs ...tg.DocumentAttributeClass) *tg.Message {
		return media(&tg.MessageMediaDocument{Document: &tg.Document{ID: 1, MimeType: mime, Attributes: attrs}}, "")
	}
	reply := func(h *tg.MessageReplyHeader) *tg.Message {
		return &tg.Message{PeerID: group, Message: "x", ReplyTo: h}
	}
	service := func(a tg.MessageActionClass) *tg.MessageService {
		return &tg.MessageService{PeerID: group, Action: a}
	}
	sticker, video := &tg.DocumentAttributeSticker{}, &tg.DocumentAttributeVideo{}

	inTopic := reply(&tg.MessageReplyHeader{ForumTopic: true, ReplyToMsgID: 55})
	topicReply := reply(&tg.MessageReplyHeader{ForumTopic: true, ReplyToMsgID: 60, ReplyToTopID: 55})
	topicQuote := reply(&tg.MessageReplyHeader{ForumTopic: true, ReplyToMsgID: 55, Quote: true, QuoteText: "q"})
	plainReply := reply(&tg.MessageReplyHeader{ReplyToMsgID: 60})
	threadReply := reply(&tg.MessageReplyHeader{ReplyToMsgID: 60, ReplyToTopID: 55})
	tgs := document("application/x-tgsticker", &tg.DocumentAttributeImageSize{}, sticker)
	webm := document("video/webm", video, sticker)

	for _, tc := range []struct {
		name   string
		filter Filter
		raw    tg.MessageClass
		want   bool
	}{
		{"Caption/photo with caption", Caption, media(photo, "hi"), true},
		{"Caption/photo without caption", Caption, media(photo, ""), false},
		{"Caption/text", Caption, &tg.Message{PeerID: group, Message: "hi"}, false},
		{"Caption/link preview", Caption, media(&tg.MessageMediaWebPage{Webpage: &tg.WebPage{URL: "u"}}, "hi"), false},

		{"Topic/message", Topic(55), inTopic, true},
		{"Topic/reply", Topic(55), topicReply, true},
		{"Topic/other topic", Topic(56), topicReply, false},
		{"Topic/reply outside topics", Topic(60), plainReply, false},
		{"Topic/comment thread", Topic(55), threadReply, false},
		{"Topic/service message", Topic(55), &tg.MessageService{PeerID: group, Action: &tg.MessageActionPinMessage{},
			ReplyTo: &tg.MessageReplyHeader{ForumTopic: true, ReplyToMsgID: 60, ReplyToTopID: 55}}, true},

		{"Reply/reply", Reply, plainReply, true},
		{"Reply/comment thread", Reply, threadReply, true},
		{"Reply/reply in topic", Reply, topicReply, true},
		{"Reply/quote of the topic message", Reply, topicQuote, true},
		{"Reply/message in topic", Reply, inTopic, false},
		{"Reply/text", Reply, &tg.Message{PeerID: group, Message: "hi"}, false},

		{"Sticker/static", Sticker, document("image/webp", sticker), true},
		{"Sticker/animated", Sticker, tgs, true},
		{"Sticker/video", Sticker, webm, true},
		{"Sticker/webp file", Sticker, document("image/webp", &tg.DocumentAttributeFilename{FileName: "a.webp"}), false},
		{"Document/webp file", Document, document("image/webp", &tg.DocumentAttributeFilename{FileName: "a.webp"}), true},
		{"Sticker/custom emoji", Sticker, document("image/webp", &tg.DocumentAttributeCustomEmoji{}), false},
		{"Sticker/webm video", Sticker, document("video/webm", video), false},
		{"Document/animated sticker", Document, tgs, false},
		{"Video/video sticker", Video, webm, false},
		{"Video/webm video", Video, document("video/webm", video), true},

		{"NewChatMembers/added", NewChatMembers, service(&tg.MessageActionChatAddUser{Users: []int64{7}}), true},
		{"NewChatMembers/link", NewChatMembers, service(&tg.MessageActionChatJoinedByLink{}), true},
		{"NewChatMembers/request", NewChatMembers, service(&tg.MessageActionChatJoinedByRequest{}), true},
		{"NewChatMembers/community", NewChatMembers, service(&tg.MessageActionChatJoinedViaCommunity{}), true},
		{"NewChatMembers/left", NewChatMembers, service(&tg.MessageActionChatDeleteUser{UserID: 7}), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			msg := types.ParseMessage(tc.raw, types.NewPeerMapFromClasses(nil, nil))
			if got := tc.filter(&Context{Message: msg}); got != tc.want {
				t.Errorf("matched = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestStickerMessageFields(t *testing.T) {
	msg := types.ParseMessage(&tg.Message{Media: &tg.MessageMediaDocument{Document: &tg.Document{
		ID: 1, MimeType: "video/webm",
		Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeVideo{}, &tg.DocumentAttributeSticker{Alt: "x"}},
	}}}, nil)
	if msg.Sticker == nil || msg.Video != nil {
		t.Errorf("Sticker = %v, Video = %v; want only Sticker set", msg.Sticker, msg.Video)
	}
}

func TestJoinedMemberIsListed(t *testing.T) {
	pm := types.NewPeerMapFromClasses([]tg.UserClass{&tg.User{ID: 7, FirstName: "Ann"}}, nil)
	for _, action := range []tg.MessageActionClass{
		&tg.MessageActionChatJoinedByLink{InviterID: 1},
		&tg.MessageActionChatJoinedByRequest{},
		&tg.MessageActionChatJoinedViaCommunity{},
	} {
		msg := types.ParseMessage(&tg.MessageService{
			PeerID: &tg.PeerChannel{ChannelID: 100}, FromID: &tg.PeerUser{UserID: 7}, Action: action,
		}, pm)
		if len(msg.NewChatMembers) != 1 || msg.NewChatMembers[0].ID != 7 {
			t.Errorf("%T: NewChatMembers = %v, want the user who joined", action, msg.NewChatMembers)
		}
		_, byRequest := action.(*tg.MessageActionChatJoinedByRequest)
		if got := msg.ChatJoinType == types.ChatJoinTypeByRequest; got != byRequest {
			t.Errorf("%T: joined by request = %t, want %t", action, got, byRequest)
		}
	}
}
