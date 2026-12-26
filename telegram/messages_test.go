package telegram

import (
	"context"
	"strings"
	"testing"

	"github.com/mtgo-labs/mtgo/telegram/fileid"
	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/telegram/types"

	"github.com/mtgo-labs/mtgo/tg"
)

func TestSearchMessagesOptions(t *testing.T) {
	cfg := &SearchMessagesOption{
		Limit:    50,
		OffsetID: 100,
		MinDate:  1640000000,
		MaxDate:  1672444800,
		FromID:   &tg.InputPeerUser{UserID: 1, AccessHash: 2},
		Filter:   &tg.InputMessagesFilterEmpty{},
	}

	if cfg.Limit != 50 {
		t.Errorf("Limit = %d, want 50", cfg.Limit)
	}
	if cfg.OffsetID != 100 {
		t.Errorf("OffsetID = %d, want 100", cfg.OffsetID)
	}
	if cfg.MinDate != 1640000000 {
		t.Errorf("MinDate = %d, want 1640000000", cfg.MinDate)
	}
	if cfg.MaxDate != 1672444800 {
		t.Errorf("MaxDate = %d, want 1672444800", cfg.MaxDate)
	}
	if cfg.FromID == nil {
		t.Error("FromID should not be nil")
	}
	if cfg.Filter == nil {
		t.Error("Filter should not be nil")
	}
}

func TestSearchGlobalOptions(t *testing.T) {
	cfg := &SearchGlobalOption{
		Limit:          20,
		OffsetRate:     5,
		OffsetID:       999,
		OffsetPeer:     &tg.InputPeerEmpty{},
		MinDate:        1000000,
		MaxDate:        2000000,
		BroadcastsOnly: true,
		GroupsOnly:     true,
	}

	if cfg.Limit != 20 {
		t.Errorf("Limit = %d, want 20", cfg.Limit)
	}
	if cfg.OffsetRate != 5 {
		t.Errorf("OffsetRate = %d, want 5", cfg.OffsetRate)
	}
	if cfg.OffsetID != 999 {
		t.Errorf("OffsetID = %d, want 999", cfg.OffsetID)
	}
	if cfg.OffsetPeer == nil {
		t.Error("OffsetPeer should not be nil")
	}
	if cfg.MinDate != 1000000 {
		t.Errorf("MinDate = %d, want 1000000", cfg.MinDate)
	}
	if cfg.MaxDate != 2000000 {
		t.Errorf("MaxDate = %d, want 2000000", cfg.MaxDate)
	}
	if !cfg.BroadcastsOnly {
		t.Error("BroadcastsOnly should be true")
	}
	if !cfg.GroupsOnly {
		t.Error("GroupsOnly should be true")
	}
}

func TestCopyMessages(t *testing.T) {
	scheduleDate := int32(12345)
	cfg := &params.CopyMessage{
		Caption:             "test caption",
		DisableNotification: true,
		ReplyToMessageID:    42,
		ReplyMarkup:         &tg.ReplyInlineMarkup{},
		ScheduleDate:        &scheduleDate,
		DropAuthor:          true,
	}

	if cfg.Caption != "test caption" {
		t.Errorf("Caption = %q, want %q", cfg.Caption, "test caption")
	}
	if !cfg.DisableNotification {
		t.Error("DisableNotification should be true")
	}
	if cfg.ReplyToMessageID != 42 {
		t.Errorf("ReplyToMessageID = %d, want 42", cfg.ReplyToMessageID)
	}
	if cfg.ReplyMarkup == nil {
		t.Error("ReplyMarkup should not be nil")
	}
	if cfg.ScheduleDate == nil || *cfg.ScheduleDate != 12345 {
		t.Error("ScheduleDate should be 12345")
	}
	if !cfg.DropAuthor {
		t.Error("DropAuthor should be true")
	}
}

func TestSendMessageProtectionAndInvertMediaFlags(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	_, err := c.SendMessage(
		context.Background(), 10, "hello",
		&params.SendMessage{NoForwards: true, InvertMedia: true},
	)
	if err != nil {
		t.Fatalf("SendMessage() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesSendMessageRequest)
	if !ok {
		t.Fatalf("expected MessagesSendMessageRequest, got %T", inv.lastCall())
	}
	if !req.Noforwards || !req.Flags.Has(14) {
		t.Fatalf("expected noforwards flag 14, flags=%032b", req.Flags)
	}
	if !req.InvertMedia || !req.Flags.Has(16) {
		t.Fatalf("expected invert_media flag 16, flags=%032b", req.Flags)
	}
	if req.Flags.Has(27) {
		t.Fatalf("unexpected stale invert_media flag 27, flags=%032b", req.Flags)
	}
}

func TestEditMessageCaption(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	_, err := c.EditMessageCaption(context.Background(), 10, 55, "new caption", nil)
	if err != nil {
		t.Fatalf("EditMessageCaption() error: %v", err)
	}
	if inv.callCount() != 1 {
		t.Fatalf("expected 1 RPC call, got %d", inv.callCount())
	}
	req, ok := inv.lastCall().(*tg.MessagesEditMessageRequest)
	if !ok {
		t.Fatalf("expected MessagesEditMessageRequest, got %T", inv.lastCall())
	}
	if req.ID != 55 {
		t.Errorf("ID = %d, want 55", req.ID)
	}
	if req.Media != nil {
		t.Error("Media should be nil for caption-only edit")
	}
}

func TestEditMessageTextParsesEditMessageUpdate(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	inv.setResult(tg.MessagesEditMessageTypeID, &tg.Updates{
		Updates: []tg.UpdateClass{
			&tg.UpdateEditMessage{
				Message: &tg.Message{
					ID:      55,
					PeerID:  &tg.PeerUser{UserID: 10},
					Message: "edited text",
				},
			},
		},
		Users: []tg.UserClass{},
		Chats: []tg.ChatClass{},
	})

	msg, err := c.EditMessageText(context.Background(), 10, 55, "edited text")
	if err != nil {
		t.Fatalf("EditMessageText() error: %v", err)
	}
	if msg == nil || msg.ID != 55 || msg.Text != "edited text" {
		t.Fatalf("EditMessageText() = %#v, want edited message 55", msg)
	}
}

func TestEditMessageCaptionParsesEditChannelMessageUpdate(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})
	inv.setResult(tg.MessagesEditMessageTypeID, &tg.Updates{
		Updates: []tg.UpdateClass{
			&tg.UpdateEditChannelMessage{
				Message: &tg.Message{
					ID:      55,
					PeerID:  &tg.PeerChannel{ChannelID: 10},
					Message: "edited caption",
				},
			},
		},
		Users: []tg.UserClass{},
		Chats: []tg.ChatClass{},
	})

	msg, err := c.EditMessageCaption(context.Background(), 10, 55, "edited caption")
	if err != nil {
		t.Fatalf("EditMessageCaption() error: %v", err)
	}
	if msg == nil || msg.ID != 55 || msg.Text != "edited caption" {
		t.Fatalf("EditMessageCaption() = %#v, want edited channel message 55", msg)
	}
}

func TestGetMessagesUsesChannelsGetMessagesForChannels(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})
	inv.setResult(tg.ChannelsGetMessagesTypeID, &tg.MessagesMessages{
		Messages: []tg.MessageClass{&tg.Message{ID: 42}},
	})

	msgs, err := c.GetMessages(context.Background(), 10, []int32{42})
	if err != nil {
		t.Fatalf("GetMessages() error: %v", err)
	}
	if len(msgs) != 1 || msgs[0].ID != 42 {
		t.Fatalf("GetMessages() = %#v, want message 42", msgs)
	}

	req, ok := inv.lastCall().(*tg.ChannelsGetMessagesRequest)
	if !ok {
		t.Fatalf("expected ChannelsGetMessagesRequest, got %T", inv.lastCall())
	}
	ch, ok := req.Channel.(*tg.InputChannel)
	if !ok {
		t.Fatalf("expected InputChannel, got %T", req.Channel)
	}
	if ch.ChannelID != 10 || ch.AccessHash != 20 {
		t.Fatalf("channel = (%d, %d), want (10, 20)", ch.ChannelID, ch.AccessHash)
	}
}

func TestGetMessagesUnresolvablePeerReturnsError(t *testing.T) {
	c, _ := newClientWithMock(t)
	// No peer cached and no way to resolve chat 424242: GetMessages must
	// fail with the resolution error instead of silently issuing the
	// peer-less messages.getMessages (which returns empty MessageEmpty
	// placeholders indistinguishable from "message has no media" — field
	// report #1).
	_, err := c.GetMessages(context.Background(), 424242, []int32{1})
	if err == nil {
		t.Fatal("GetMessages() with unresolvable peer must return an error")
	}
	if !strings.Contains(err.Error(), "resolve") {
		t.Fatalf("error should mention resolution, got: %v", err)
	}
}

func TestEditMessageCaptionWithOptions(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	_, err := c.EditMessageCaption(
		context.Background(), 10, 55, "cap",
		&params.EditMessage{ReplyMarkup: &tg.ReplyInlineMarkup{}},
	)
	if err != nil {
		t.Fatalf("EditMessageCaption() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesEditMessageRequest)
	if !ok {
		t.Fatalf("expected MessagesEditMessageRequest, got %T", inv.lastCall())
	}
	if req.ReplyMarkup == nil {
		t.Error("expected ReplyMarkup to be set")
	}
}

func TestEditMessageMedia(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	media := &tg.InputMediaPhoto{
		ID: &tg.InputPhoto{ID: 1, AccessHash: 2, FileReference: []byte{}},
	}
	_, err := c.EditMessageMedia(context.Background(), 10, 55, media)
	if err != nil {
		t.Fatalf("EditMessageMedia() error: %v", err)
	}
	if inv.callCount() != 1 {
		t.Fatalf("expected 1 RPC call, got %d", inv.callCount())
	}
	req, ok := inv.lastCall().(*tg.MessagesEditMessageRequest)
	if !ok {
		t.Fatalf("expected MessagesEditMessageRequest, got %T", inv.lastCall())
	}
	if req.Media == nil {
		t.Error("Media should not be nil")
	}
}

func TestEditMessageReplyMarkup(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	markup := &tg.ReplyInlineMarkup{}
	_, err := c.EditMessageReplyMarkup(context.Background(), 10, 55, markup)
	if err != nil {
		t.Fatalf("EditMessageReplyMarkup() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesEditMessageRequest)
	if !ok {
		t.Fatalf("expected MessagesEditMessageRequest, got %T", inv.lastCall())
	}
	if req.ReplyMarkup == nil {
		t.Error("ReplyMarkup should not be nil")
	}
}

func TestEditMessageCaptionPeerNotFound(t *testing.T) {
	c, _ := newClientWithMock(t)
	_, err := c.EditMessageCaption(context.Background(), 999, 1, "x")
	if err == nil {
		t.Fatal("expected error for unresolved peer")
	}
}

func TestSearchMessages(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	inv.setResult(tg.MessagesSearchTypeID, &tg.MessagesMessages{
		Messages: []tg.MessageClass{},
		Users:    []tg.UserClass{},
		Chats:    []tg.ChatClass{},
	})

	_, err := c.SearchMessages(
		context.Background(), 10, "hello",
		&SearchMessagesOption{Limit: 25},
	)
	if err != nil {
		t.Fatalf("SearchMessages() error: %v", err)
	}
	if inv.callCount() != 1 {
		t.Fatalf("expected 1 RPC call, got %d", inv.callCount())
	}
	req, ok := inv.lastCall().(*tg.MessagesSearchRequest)
	if !ok {
		t.Fatalf("expected MessagesSearchRequest, got %T", inv.lastCall())
	}
	if req.Q != "hello" {
		t.Errorf("Q = %q, want %q", req.Q, "hello")
	}
	if req.Limit != 25 {
		t.Errorf("Limit = %d, want 25", req.Limit)
	}
}

func TestSearchMessagesDefaultLimit(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	inv.setResult(tg.MessagesSearchTypeID, &tg.MessagesMessages{
		Messages: []tg.MessageClass{},
		Users:    []tg.UserClass{},
		Chats:    []tg.ChatClass{},
	})

	_, _ = c.SearchMessages(context.Background(), 10, "test")
	req, ok := inv.lastCall().(*tg.MessagesSearchRequest)
	if !ok {
		t.Fatalf("expected MessagesSearchRequest, got %T", inv.lastCall())
	}
	if req.Limit != 100 {
		t.Errorf("default Limit = %d, want 100", req.Limit)
	}
}

func TestSearchGlobal(t *testing.T) {
	c, inv := newClientWithMock(t)

	inv.setResult(tg.MessagesSearchGlobalTypeID, &tg.MessagesMessages{
		Messages: []tg.MessageClass{},
		Users:    []tg.UserClass{},
		Chats:    []tg.ChatClass{},
	})

	_, err := c.SearchGlobal(
		context.Background(), "world",
		&SearchGlobalOption{Limit: 10},
	)
	if err != nil {
		t.Fatalf("SearchGlobal() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesSearchGlobalRequest)
	if !ok {
		t.Fatalf("expected MessagesSearchGlobalRequest, got %T", inv.lastCall())
	}
	if req.Q != "world" {
		t.Errorf("Q = %q, want %q", req.Q, "world")
	}
	if req.Limit != 10 {
		t.Errorf("Limit = %d, want 10", req.Limit)
	}
}

func TestSearchMessagesPeerError(t *testing.T) {
	c, _ := newClientWithMock(t)
	_, err := c.SearchMessages(context.Background(), 999, "test")
	if err == nil {
		t.Fatal("expected error for unresolved peer")
	}
}

func TestSearchMessagesCount(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	inv.setResult(tg.MessagesSearchTypeID, &tg.MessagesMessagesSlice{
		Count:    42,
		Messages: []tg.MessageClass{},
		Users:    []tg.UserClass{},
		Chats:    []tg.ChatClass{},
	})

	count, err := c.SearchMessagesCount(context.Background(), 10, "hello")
	if err != nil {
		t.Fatalf("SearchMessagesCount() error: %v", err)
	}
	if count != 42 {
		t.Errorf("count = %d, want 42", count)
	}
	req, ok := inv.lastCall().(*tg.MessagesSearchRequest)
	if !ok {
		t.Fatalf("expected MessagesSearchRequest, got %T", inv.lastCall())
	}
	if req.Limit != 1 {
		t.Errorf("Limit = %d, want 1 (minimal for count)", req.Limit)
	}
}

func TestSearchGlobalCount(t *testing.T) {
	c, inv := newClientWithMock(t)

	inv.setResult(tg.MessagesSearchGlobalTypeID, &tg.MessagesChannelMessages{
		Count:    99,
		Messages: []tg.MessageClass{},
		Users:    []tg.UserClass{},
		Chats:    []tg.ChatClass{},
	})

	count, err := c.SearchGlobalCount(context.Background(), "test")
	if err != nil {
		t.Fatalf("SearchGlobalCount() error: %v", err)
	}
	if count != 99 {
		t.Errorf("count = %d, want 99", count)
	}
	req, ok := inv.lastCall().(*tg.MessagesSearchGlobalRequest)
	if !ok {
		t.Fatalf("expected MessagesSearchGlobalRequest, got %T", inv.lastCall())
	}
	if req.Limit != 1 {
		t.Errorf("Limit = %d, want 1 (minimal for count)", req.Limit)
	}
}

func TestReadHistory(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	inv.setResult(tg.ChannelsReadHistoryTypeID, &tg.Updates{})

	err := c.ReadChatHistory(context.Background(), 10, 500)
	if err != nil {
		t.Fatalf("ReadChatHistory() error: %v", err)
	}
	// A channel/supergroup peer must dispatch to channels.readHistory, not
	// messages.readHistory (which silently no-ops for channels).
	req, ok := inv.lastCall().(*tg.ChannelsReadHistoryRequest)
	if !ok {
		t.Fatalf("expected ChannelsReadHistoryRequest, got %T", inv.lastCall())
	}
	ch, ok := req.Channel.(*tg.InputChannel)
	if !ok {
		t.Fatalf("expected *tg.InputChannel, got %T", req.Channel)
	}
	if ch.ChannelID != 10 || ch.AccessHash != 20 {
		t.Errorf("Channel = (%d, %d), want (10, 20)", ch.ChannelID, ch.AccessHash)
	}
	if req.MaxID != 500 {
		t.Errorf("MaxID = %d, want 500", req.MaxID)
	}
}

func TestReadHistoryBasicChat(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChat{ChatID: 10})

	inv.setResult(tg.MessagesReadHistoryTypeID, &tg.MessagesAffectedMessages{
		PTS:      100,
		PTSCount: 5,
	})

	if err := c.ReadChatHistory(context.Background(), 10, 500); err != nil {
		t.Fatalf("ReadChatHistory() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesReadHistoryRequest)
	if !ok {
		t.Fatalf("expected MessagesReadHistoryRequest for basic chat, got %T", inv.lastCall())
	}
	if req.MaxID != 500 {
		t.Errorf("MaxID = %d, want 500", req.MaxID)
	}
}

func TestReadMentions(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	inv.setResult(tg.MessagesReadMentionsTypeID, &tg.MessagesAffectedHistory{
		PTS:      100,
		PTSCount: 3,
		Offset:   0,
	})

	err := c.ReadMentions(context.Background(), 10)
	if err != nil {
		t.Fatalf("ReadMentions() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesReadMentionsRequest)
	if !ok {
		t.Fatalf("expected MessagesReadMentionsRequest, got %T", inv.lastCall())
	}
	if req.Peer == nil {
		t.Error("Peer should not be nil")
	}
}

func TestReadReactions(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	inv.setResult(tg.MessagesReadReactionsTypeID, &tg.MessagesAffectedHistory{
		PTS:      100,
		PTSCount: 2,
		Offset:   0,
	})

	err := c.ReadReactions(context.Background(), 10)
	if err != nil {
		t.Fatalf("ReadReactions() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesReadReactionsRequest)
	if !ok {
		t.Fatalf("expected MessagesReadReactionsRequest, got %T", inv.lastCall())
	}
	if req.Peer == nil {
		t.Error("Peer should not be nil")
	}
}

func TestReadHistoryPeerError(t *testing.T) {
	c, _ := newClientWithMock(t)
	err := c.ReadChatHistory(context.Background(), 999, 0)
	if err == nil {
		t.Fatal("expected error for unresolved peer")
	}
}

func TestSendReaction(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	err := c.SendReaction(context.Background(), 10, 55, []types.Reaction{{Emoji: "\U0001F525"}})
	if err != nil {
		t.Fatalf("SendReaction() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesSendReactionRequest)
	if !ok {
		t.Fatalf("expected MessagesSendReactionRequest, got %T", inv.lastCall())
	}
	if req.MsgID != 55 {
		t.Errorf("MsgID = %d, want 55", req.MsgID)
	}
	if len(req.Reaction) != 1 {
		t.Fatalf("expected 1 reaction, got %d", len(req.Reaction))
	}
}

func TestSendReactionMultiple(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	err := c.SendReaction(
		context.Background(), 10, 55,
		[]types.Reaction{
			{Emoji: "\U0001F525"},
			{CustomEmojiID: "12345"},
		},
	)
	if err != nil {
		t.Fatalf("SendReaction() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesSendReactionRequest)
	if !ok {
		t.Fatalf("expected MessagesSendReactionRequest, got %T", inv.lastCall())
	}
	if len(req.Reaction) != 2 {
		t.Errorf("expected 2 reactions, got %d", len(req.Reaction))
	}
}

func TestSendReactionWithOptions(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	err := c.SendReaction(
		context.Background(), 10, 55,
		[]types.Reaction{{Emoji: "\U0001F525"}},
		&params.SendReactionOption{Big: true, AddToRecent: true},
	)
	if err != nil {
		t.Fatalf("SendReaction() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesSendReactionRequest)
	if !ok {
		t.Fatalf("expected MessagesSendReactionRequest, got %T", inv.lastCall())
	}
	if !req.Big {
		t.Error("Big = false, want true")
	}
	if !req.AddToRecent {
		t.Error("AddToRecent = false, want true")
	}
}

func TestSendPaidReaction(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	err := c.SendPaidReaction(context.Background(), 10, 55, 100)
	if err != nil {
		t.Fatalf("SendPaidReaction() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesSendPaidReactionRequest)
	if !ok {
		t.Fatalf("expected MessagesSendPaidReactionRequest, got %T", inv.lastCall())
	}
	if req.MsgID != 55 {
		t.Errorf("MsgID = %d, want 55", req.MsgID)
	}
	if req.Count != 100 {
		t.Errorf("Count = %d, want 100", req.Count)
	}
}

func TestSendReactionPeerError(t *testing.T) {
	c, _ := newClientWithMock(t)
	err := c.SendReaction(context.Background(), 999, 1, []types.Reaction{{Emoji: "\U0001F44D"}})
	if err == nil {
		t.Fatal("expected error for unresolved peer")
	}
}

func TestVotePoll(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	options := [][]byte{[]byte("opt1"), []byte("opt2")}
	err := c.VotePoll(context.Background(), 10, 55, options)
	if err != nil {
		t.Fatalf("VotePoll() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesSendVoteRequest)
	if !ok {
		t.Fatalf("expected MessagesSendVoteRequest, got %T", inv.lastCall())
	}
	if req.MsgID != 55 {
		t.Errorf("MsgID = %d, want 55", req.MsgID)
	}
	if len(req.Options) != 2 {
		t.Errorf("expected 2 options, got %d", len(req.Options))
	}
}

func TestStopPoll(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	// StopPoll fetches the message to obtain the poll's existing ID, then closes
	// it via editMessage with Closed set.
	inv.setResult(tg.ChannelsGetMessagesTypeID, &tg.MessagesMessages{
		Messages: []tg.MessageClass{
			&tg.Message{ID: 55, Media: &tg.MessageMediaPoll{Poll: &tg.Poll{ID: 777}}},
		},
	})

	if err := c.StopPoll(context.Background(), 10, 55); err != nil {
		t.Fatalf("StopPoll() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesEditMessageRequest)
	if !ok {
		t.Fatalf("expected MessagesEditMessageRequest, got %T", inv.lastCall())
	}
	if req.ID != 55 {
		t.Errorf("ID = %d, want 55", req.ID)
	}
	poll, ok := req.Media.(*tg.InputMediaPoll)
	if !ok {
		t.Fatalf("expected *tg.InputMediaPoll, got %T", req.Media)
	}
	if poll.Poll == nil {
		t.Fatal("InputMediaPoll.Poll is nil")
	}
	if poll.Poll.ID != 777 {
		t.Errorf("poll ID = %d, want 777 (fetched from the message)", poll.Poll.ID)
	}
	if !poll.Poll.Closed {
		t.Error("poll should be closed")
	}
}

func TestVotePollPeerError(t *testing.T) {
	c, _ := newClientWithMock(t)
	err := c.VotePoll(context.Background(), 999, 1, [][]byte{[]byte("a")})
	if err == nil {
		t.Fatal("expected error for unresolved peer")
	}
}

func TestSendContact(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	_, err := c.SendContact(context.Background(), 10, "+1234567890", "John", "Doe")
	if err != nil {
		t.Fatalf("SendContact() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesSendMediaRequest)
	if !ok {
		t.Fatalf("expected MessagesSendMediaRequest, got %T", inv.lastCall())
	}
	media, ok := req.Media.(*tg.InputMediaContact)
	if !ok {
		t.Fatalf("expected InputMediaContact, got %T", req.Media)
	}
	if media.PhoneNumber != "+1234567890" {
		t.Errorf("PhoneNumber = %q, want +1234567890", media.PhoneNumber)
	}
	if media.FirstName != "John" {
		t.Errorf("FirstName = %q, want John", media.FirstName)
	}
	if media.LastName != "Doe" {
		t.Errorf("LastName = %q, want Doe", media.LastName)
	}
}

func TestSendMediaResolvesPeerFromDialogs(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResult(tg.MessagesGetDialogsTypeID, &tg.MessagesDialogs{
		Dialogs: []tg.DialogClass{
			&tg.Dialog{
				Peer:       &tg.PeerChannel{ChannelID: 4461866327},
				TopMessage: 7,
			},
		},
		Messages: []tg.MessageClass{
			&tg.Message{ID: 7, Date: 123},
		},
		Chats: []tg.ChatClass{
			&tg.Channel{ID: 4461866327, AccessHash: 998877},
		},
	})

	_, err := c.SendMedia(
		context.Background(),
		-1004461866327,
		&tg.InputMediaPhoto{ID: &tg.InputPhoto{ID: 1, AccessHash: 2}},
		"caption",
		nil,
	)
	if err != nil {
		t.Fatalf("SendMedia() error: %v", err)
	}

	req, ok := inv.lastCall().(*tg.MessagesSendMediaRequest)
	if !ok {
		t.Fatalf("expected MessagesSendMediaRequest, got %T", inv.lastCall())
	}
	peer, ok := req.Peer.(*tg.InputPeerChannel)
	if !ok {
		t.Fatalf("Peer = %T, want *tg.InputPeerChannel", req.Peer)
	}
	if peer.ChannelID != 4461866327 {
		t.Errorf("ChannelID = %d, want 4461866327", peer.ChannelID)
	}
	if peer.AccessHash != 998877 {
		t.Errorf("AccessHash = %d, want 998877", peer.AccessHash)
	}
}

func TestSendMediaBotEnrichesCachedZeroAccessHashPeer(t *testing.T) {
	c, inv := newClientWithMock(t)
	st := NewMemoryStorage()
	if err := st.SetIsBot(true); err != nil {
		t.Fatalf("SetIsBot() = %v", err)
	}
	c.storage = st
	c.CachePeer(12345, &tg.InputPeerUser{UserID: 12345, AccessHash: 0})
	inv.setResult(tg.UsersGetUsersTypeID, &tg.GenericVector{
		Items: []tg.TLObject{
			&tg.User{ID: 12345, AccessHash: 667788},
		},
	})

	_, err := c.SendMedia(
		context.Background(),
		12345,
		&tg.InputMediaPhoto{ID: &tg.InputPhoto{ID: 1, AccessHash: 2}},
		"caption",
		nil,
	)
	if err != nil {
		t.Fatalf("SendMedia() error: %v", err)
	}

	req, ok := inv.lastCall().(*tg.MessagesSendMediaRequest)
	if !ok {
		t.Fatalf("expected MessagesSendMediaRequest, got %T", inv.lastCall())
	}
	peer, ok := req.Peer.(*tg.InputPeerUser)
	if !ok {
		t.Fatalf("Peer = %T, want *tg.InputPeerUser", req.Peer)
	}
	if peer.UserID != 12345 {
		t.Errorf("UserID = %d, want 12345", peer.UserID)
	}
	if peer.AccessHash != 667788 {
		t.Errorf("AccessHash = %d, want 667788", peer.AccessHash)
	}
}

func TestSendLocation(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	_, err := c.SendLocation(context.Background(), 10, 40.7128, -74.0060)
	if err != nil {
		t.Fatalf("SendLocation() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesSendMediaRequest)
	if !ok {
		t.Fatalf("expected MessagesSendMediaRequest, got %T", inv.lastCall())
	}
	media, ok := req.Media.(*tg.InputMediaGeoPoint)
	if !ok {
		t.Fatalf("expected InputMediaGeoPoint, got %T", req.Media)
	}
	geo, ok := media.GeoPoint.(*tg.InputGeoPoint)
	if !ok {
		t.Fatalf("expected InputGeoPointTL, got %T", media.GeoPoint)
	}
	if geo.Lat != 40.7128 {
		t.Errorf("Lat = %f, want 40.7128", geo.Lat)
	}
	if geo.Long != -74.0060 {
		t.Errorf("Long = %f, want -74.0060", geo.Long)
	}
}

func TestSendLocationWithReply(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	_, err := c.SendLocation(
		context.Background(), 10, 1.0, 2.0,
		&params.SendLocation{ReplyToMessageID: 42},
	)
	if err != nil {
		t.Fatalf("SendLocation() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesSendMediaRequest)
	if !ok {
		t.Fatalf("expected MessagesSendMediaRequest, got %T", inv.lastCall())
	}
	if req.ReplyTo == nil {
		t.Error("expected ReplyTo to be set")
	}
}

func TestSendContactPeerError(t *testing.T) {
	c, _ := newClientWithMock(t)
	_, err := c.SendContact(context.Background(), 999, "+1", "A", "B")
	if err == nil {
		t.Fatal("expected error for unresolved peer")
	}
}

func TestSendVenue(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	_, err := c.SendVenue(context.Background(), 10, 40.7128, -74.0060, "NYC", "123 Main St")
	if err != nil {
		t.Fatalf("SendVenue() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesSendMediaRequest)
	if !ok {
		t.Fatalf("expected MessagesSendMediaRequest, got %T", inv.lastCall())
	}
	media, ok := req.Media.(*tg.InputMediaVenue)
	if !ok {
		t.Fatalf("expected InputMediaVenue, got %T", req.Media)
	}
	if media.Title != "NYC" {
		t.Errorf("Title = %q, want NYC", media.Title)
	}
	if media.Address != "123 Main St" {
		t.Errorf("Address = %q, want 123 Main St", media.Address)
	}
}

func TestSendDice(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	_, err := c.SendDice(context.Background(), 10)
	if err != nil {
		t.Fatalf("SendDice() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesSendMediaRequest)
	if !ok {
		t.Fatalf("expected MessagesSendMediaRequest, got %T", inv.lastCall())
	}
	media, ok := req.Media.(*tg.InputMediaDice)
	if !ok {
		t.Fatalf("expected InputMediaDice, got %T", req.Media)
	}
	if media.Emoticon != "\U0001F3B2" {
		t.Errorf("Emoticon = %q, want \U0001F3B2", media.Emoticon)
	}
}

func TestSendDiceCustomEmoticon(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	_, err := c.SendDice(
		context.Background(), 10,
		&params.SendDice{Emoticon: "\U0001F3AF"},
	)
	if err != nil {
		t.Fatalf("SendDice() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesSendMediaRequest)
	if !ok {
		t.Fatalf("expected MessagesSendMediaRequest, got %T", inv.lastCall())
	}
	media, ok := req.Media.(*tg.InputMediaDice)
	if !ok {
		t.Fatalf("expected InputMediaDice, got %T", req.Media)
	}
	if media.Emoticon != "\U0001F3AF" {
		t.Errorf("Emoticon = %q, want \U0001F3AF", media.Emoticon)
	}
}

func TestSendPoll(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	_, err := c.SendPoll(context.Background(), 10, "What is your fav?", []string{"A", "B", "C"})
	if err != nil {
		t.Fatalf("SendPoll() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesSendMediaRequest)
	if !ok {
		t.Fatalf("expected MessagesSendMediaRequest, got %T", inv.lastCall())
	}
	media, ok := req.Media.(*tg.InputMediaPoll)
	if !ok {
		t.Fatalf("expected InputMediaPoll, got %T", req.Media)
	}
	if media.Poll == nil {
		t.Fatal("Poll should not be nil")
	}
	questionText := ""
	if media.Poll.Question != nil {
		questionText = media.Poll.Question.Text
	}
	if questionText != "What is your fav?" {
		t.Errorf("Question = %q, want %q", questionText, "What is your fav?")
	}
	if len(media.Poll.Answers) != 3 {
		t.Errorf("expected 3 answers, got %d", len(media.Poll.Answers))
	}
}

func TestSendCachedMedia(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})
	cachedFileID, err := fileid.Encode(fileid.FileID{
		Type:          fileid.FileTypeDocument,
		DCID:          4,
		ID:            100,
		AccessHash:    200,
		FileReference: []byte{1, 2, 3},
	})
	if err != nil {
		t.Fatalf("encode file_id: %v", err)
	}

	_, err = c.SendCachedMedia(
		context.Background(), 10, cachedFileID,
		&params.SendMessage{ReplyToMessageID: 10},
	)
	if err != nil {
		t.Fatalf("SendCachedMedia() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesSendMediaRequest)
	if !ok {
		t.Fatalf("expected MessagesSendMediaRequest, got %T", inv.lastCall())
	}
	_, ok = req.Media.(*tg.InputMediaDocument)
	if !ok {
		t.Fatalf("expected InputMediaDocument, got %T", req.Media)
	}
}

func TestSendCachedMediaProtectionAndInvertMediaFlags(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})
	cachedFileID, err := fileid.Encode(fileid.FileID{
		Type:          fileid.FileTypeDocument,
		DCID:          4,
		ID:            100,
		AccessHash:    200,
		FileReference: []byte{1, 2, 3},
	})
	if err != nil {
		t.Fatalf("encode file_id: %v", err)
	}

	_, err = c.SendCachedMedia(
		context.Background(), 10, cachedFileID,
		&params.SendMessage{NoForwards: true, InvertMedia: true},
	)
	if err != nil {
		t.Fatalf("SendCachedMedia() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesSendMediaRequest)
	if !ok {
		t.Fatalf("expected MessagesSendMediaRequest, got %T", inv.lastCall())
	}
	if !req.Noforwards || !req.Flags.Has(14) {
		t.Fatalf("expected noforwards flag 14, flags=%032b", req.Flags)
	}
	if !req.InvertMedia || !req.Flags.Has(16) {
		t.Fatalf("expected invert_media flag 16, flags=%032b", req.Flags)
	}
	if req.Flags.Has(27) {
		t.Fatalf("unexpected stale invert_media flag 27, flags=%032b", req.Flags)
	}
}

func TestSendMediaGroupProtectionAndInvertMediaFlags(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	items := []*tg.InputSingleMedia{
		{
			Media: &tg.InputMediaPhoto{
				ID: &tg.InputPhoto{ID: 1, AccessHash: 2, FileReference: []byte{}},
			},
			RandomID: 1,
			Message:  "caption",
		},
	}
	_, err := c.SendMediaGroup(
		context.Background(), 10, items,
		&params.SendMessage{NoForwards: true, InvertMedia: true},
	)
	if err != nil {
		t.Fatalf("SendMediaGroup() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesSendMultiMediaRequest)
	if !ok {
		t.Fatalf("expected MessagesSendMultiMediaRequest, got %T", inv.lastCall())
	}
	if !req.Noforwards || !req.Flags.Has(14) {
		t.Fatalf("expected noforwards flag 14, flags=%032b", req.Flags)
	}
	if !req.InvertMedia || !req.Flags.Has(16) {
		t.Fatalf("expected invert_media flag 16, flags=%032b", req.Flags)
	}
	if req.Flags.Has(27) {
		t.Fatalf("unexpected stale invert_media flag 27, flags=%032b", req.Flags)
	}
}

func TestEditMessageInvertMediaFlag(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	_, err := c.EditMessageText(
		context.Background(), 10, 55, "edited",
		&params.EditMessage{InvertMedia: true},
	)
	if err != nil {
		t.Fatalf("EditMessageText() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesEditMessageRequest)
	if !ok {
		t.Fatalf("expected MessagesEditMessageRequest, got %T", inv.lastCall())
	}
	if !req.InvertMedia || !req.Flags.Has(16) {
		t.Fatalf("expected invert_media flag 16, flags=%032b", req.Flags)
	}
	if req.Flags.Has(26) {
		t.Fatalf("unexpected stale invert_media flag 26, flags=%032b", req.Flags)
	}
}

func TestEditMessageMediaFlag(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	media := &tg.InputMediaPhoto{
		ID: &tg.InputPhoto{ID: 1, AccessHash: 2, FileReference: []byte{}},
	}
	_, err := c.EditMessageMedia(context.Background(), 10, 55, media)
	if err != nil {
		t.Fatalf("EditMessageMedia() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesEditMessageRequest)
	if !ok {
		t.Fatalf("expected MessagesEditMessageRequest, got %T", inv.lastCall())
	}
	if req.Media == nil || !req.Flags.Has(14) {
		t.Fatalf("expected media flag 14, flags=%032b", req.Flags)
	}
	if req.Flags.Has(13) {
		t.Fatalf("unexpected stale media flag 13, flags=%032b", req.Flags)
	}
}

func TestEditMessageMediaShowCaptionAbove(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	media := &tg.InputMediaPhoto{ID: &tg.InputPhoto{ID: 1}}
	_, err := c.EditMessageMedia(
		context.Background(), 10, 55, media,
		&params.EditMessage{ShowCaptionAboveMedia: true},
	)
	if err != nil {
		t.Fatalf("EditMessageMedia() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesEditMessageRequest)
	if !ok {
		t.Fatalf("expected MessagesEditMessageRequest, got %T", inv.lastCall())
	}
	if !req.InvertMedia || !req.Flags.Has(16) {
		t.Fatalf("expected invert_media flag 16, flags=%032b", req.Flags)
	}
}

func TestEditInlineFlags(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResult(tg.MessagesEditInlineBotMessageTypeID, &tg.BoolTrue{})
	inlineID := &tg.InputBotInlineMessageID{DCID: 1, ID: 2, AccessHash: 3}

	_, err := c.EditInlineText(
		context.Background(), inlineID, "edited",
		&EditInlineOpts{NoWebpage: true, InvertMedia: true},
	)
	if err != nil {
		t.Fatalf("EditInlineText() error: %v", err)
	}
	textReq, ok := inv.lastCall().(*tg.MessagesEditInlineBotMessageRequest)
	if !ok {
		t.Fatalf("expected MessagesEditInlineBotMessageRequest, got %T", inv.lastCall())
	}
	if !textReq.Flags.Has(1) {
		t.Fatalf("expected no_webpage flag 1, flags=%032b", textReq.Flags)
	}
	if !textReq.Flags.Has(16) {
		t.Fatalf("expected invert_media flag 16, flags=%032b", textReq.Flags)
	}
	if textReq.Flags.Has(0) || textReq.Flags.Has(26) {
		t.Fatalf("unexpected stale inline text flags, flags=%032b", textReq.Flags)
	}

	media := &tg.InputMediaPhoto{
		ID: &tg.InputPhoto{ID: 1, AccessHash: 2, FileReference: []byte{}},
	}
	_, err = c.EditInlineMedia(context.Background(), inlineID, media)
	if err != nil {
		t.Fatalf("EditInlineMedia() error: %v", err)
	}
	mediaReq, ok := inv.lastCall().(*tg.MessagesEditInlineBotMessageRequest)
	if !ok {
		t.Fatalf("expected MessagesEditInlineBotMessageRequest, got %T", inv.lastCall())
	}
	if mediaReq.Media == nil || !mediaReq.Flags.Has(14) {
		t.Fatalf("expected media flag 14, flags=%032b", mediaReq.Flags)
	}
	if mediaReq.Flags.Has(13) {
		t.Fatalf("unexpected stale inline media flag 13, flags=%032b", mediaReq.Flags)
	}
}

func TestSendPollQuizCorrectAnswers(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	_, err := c.SendPoll(context.Background(), 10, "Capital of France?", []string{"Paris", "London", "Berlin"},
		&params.SendPoll{Quiz: true, CorrectAnswers: []int32{0}})
	if err != nil {
		t.Fatalf("SendPoll() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesSendMediaRequest)
	if !ok {
		t.Fatalf("expected MessagesSendMediaRequest, got %T", inv.lastCall())
	}
	media, ok := req.Media.(*tg.InputMediaPoll)
	if !ok {
		t.Fatalf("expected InputMediaPoll, got %T", req.Media)
	}
	if len(media.CorrectAnswers) != 1 || media.CorrectAnswers[0] != 0 {
		t.Fatalf("correct answers = %v, want [0] (option indices)", media.CorrectAnswers)
	}
	media.SetFlags() // the encoder computes flags at wire time
	if !media.Flags.Has(0) {
		t.Fatal("correct_answers flag bit 0 not set")
	}
}

func TestSendPollPeerError(t *testing.T) {
	c, _ := newClientWithMock(t)
	_, err := c.SendPoll(context.Background(), 999, "Q?", []string{"A"})
	if err == nil {
		t.Fatal("expected error for unresolved peer")
	}
}

func TestSendContactVcard(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	_, err := c.SendContact(context.Background(), 10, "+123", "A", "B",
		&params.SendContact{Vcard: "BEGIN:VCARD\nVERSION:3.0\nEND:VCARD"})
	if err != nil {
		t.Fatalf("SendContact() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesSendMediaRequest)
	if !ok {
		t.Fatalf("expected MessagesSendMediaRequest, got %T", inv.lastCall())
	}
	media, ok := req.Media.(*tg.InputMediaContact)
	if !ok {
		t.Fatalf("expected InputMediaContact, got %T", req.Media)
	}
	if media.Vcard != "BEGIN:VCARD\nVERSION:3.0\nEND:VCARD" {
		t.Errorf("vcard = %q", media.Vcard)
	}
}

func TestSendLocationLive(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	live := int32(3600)
	heading := int32(90)
	_, err := c.SendLocation(context.Background(), 10, 1.5, 2.5,
		&params.SendLocation{LivePeriod: &live, Heading: &heading})
	if err != nil {
		t.Fatalf("SendLocation() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesSendMediaRequest)
	if !ok {
		t.Fatalf("expected MessagesSendMediaRequest, got %T", inv.lastCall())
	}
	media, ok := req.Media.(*tg.InputMediaGeoLive)
	if !ok {
		t.Fatalf("expected InputMediaGeoLive, got %T", req.Media)
	}
	if media.Period != 3600 || media.Heading != 90 {
		t.Errorf("live location = %#v, want period 3600 heading 90", media)
	}
}

func TestSendVenueFoursquare(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	_, err := c.SendVenue(context.Background(), 10, 48.85, 2.29, "Tower", "Paris",
		&params.SendVenue{FoursquareID: "fsq1", FoursquareType: "landmark"})
	if err != nil {
		t.Fatalf("SendVenue() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesSendMediaRequest)
	if !ok {
		t.Fatalf("expected MessagesSendMediaRequest, got %T", inv.lastCall())
	}
	media, ok := req.Media.(*tg.InputMediaVenue)
	if !ok {
		t.Fatalf("expected InputMediaVenue, got %T", req.Media)
	}
	if media.Provider != "foursquare" || media.VenueID != "fsq1" || media.VenueType != "landmark" {
		t.Errorf("venue = %#v, want foursquare mapping", media)
	}
}

func TestSendPollFlags(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	solution := "Because"
	_, err := c.SendPoll(context.Background(), 10, "Q?", []string{"A", "B"},
		&params.SendPoll{Quiz: true, PublicVoters: true, Solution: &solution})
	if err != nil {
		t.Fatalf("SendPoll() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesSendMediaRequest)
	if !ok {
		t.Fatalf("expected MessagesSendMediaRequest, got %T", inv.lastCall())
	}
	media, ok := req.Media.(*tg.InputMediaPoll)
	if !ok {
		t.Fatalf("expected InputMediaPoll, got %T", req.Media)
	}
	if !media.Poll.Quiz || !media.Poll.PublicVoters {
		t.Errorf("poll flags = %#v", media.Poll)
	}
	if media.Solution != "Because" {
		t.Errorf("solution = %q", media.Solution)
	}
}

func TestSortEntities(t *testing.T) {
	entities := []tg.MessageEntityClass{
		&tg.MessageEntityBold{Offset: 5, Length: 2},
		&tg.MessageEntityItalic{Offset: 0, Length: 3},
		&tg.MessageEntityBold{Offset: 0, Length: 3},
		&tg.MessageEntityCode{Offset: 0, Length: 3},
	}
	SortEntities(entities)
	// (offset, length, constructor id): the three offset-0/length-3 entities
	// order by id, then the offset-5 one lands last.
	if _, ok := entities[0].(*tg.MessageEntityCode); !ok {
		t.Fatalf("first = %#v, want the lowest constructor id first", entities[0])
	}
	if off := entityOffset(entities[3]); off != 5 {
		t.Fatalf("last offset = %d, want 5", off)
	}
}

func TestDeleteMessagesRevokeDefault(t *testing.T) {
	tests := []struct {
		name       string
		opts       []*params.DeleteMessages
		wantRevoke bool
	}{
		{name: "no options defaults to revoke", opts: nil, wantRevoke: true},
		{name: "nil option defaults to revoke", opts: []*params.DeleteMessages{nil}, wantRevoke: true},
		{name: "explicit true", opts: []*params.DeleteMessages{{Revoke: true}}, wantRevoke: true},
		{name: "explicit false", opts: []*params.DeleteMessages{{Revoke: false}}, wantRevoke: false},
		{name: "non-nil empty struct honors false", opts: []*params.DeleteMessages{{}}, wantRevoke: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, inv := newClientWithMock(t)
			c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
			inv.setResult(tg.MessagesDeleteMessagesTypeID, &tg.MessagesAffectedMessages{
				PTS:      42,
				PTSCount: 2,
			})

			ptsCount, err := c.DeleteMessages(context.Background(), 10, []int32{100, 101}, tt.opts...)
			if err != nil {
				t.Fatalf("DeleteMessages() error: %v", err)
			}
			if ptsCount != 2 {
				t.Errorf("ptsCount = %d, want 2", ptsCount)
			}
			req, ok := inv.lastCall().(*tg.MessagesDeleteMessagesRequest)
			if !ok {
				t.Fatalf("expected *tg.MessagesDeleteMessagesRequest, got %T", inv.lastCall())
			}
			if req.Revoke != tt.wantRevoke {
				t.Errorf("Revoke = %v, want %v", req.Revoke, tt.wantRevoke)
			}
			if len(req.ID) != 2 || req.ID[0] != 100 || req.ID[1] != 101 {
				t.Errorf("ID = %v, want [100 101]", req.ID)
			}
		})
	}
}

func TestDeleteWrappersRevokeDefault(t *testing.T) {
	newSetup := func(t *testing.T) (*Client, *mockMessagesInvoker) {
		t.Helper()
		c, inv := newClientWithMock(t)
		c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
		inv.setResult(tg.MessagesDeleteMessagesTypeID, &tg.MessagesAffectedMessages{
			PTS:      10,
			PTSCount: 1,
		})
		return c, inv
	}

	t.Run("Message.Delete defaults to revoke", func(t *testing.T) {
		c, inv := newSetup(t)
		msg := &types.Message{ID: 77, ChatID: 10}
		msg.SetBinder(c)

		if _, err := msg.Delete(); err != nil {
			t.Fatalf("msg.Delete() error: %v", err)
		}
		req, ok := inv.lastCall().(*tg.MessagesDeleteMessagesRequest)
		if !ok {
			t.Fatalf("expected *tg.MessagesDeleteMessagesRequest, got %T", inv.lastCall())
		}
		if !req.Revoke {
			t.Error("msg.Delete() sent Revoke=false, want true")
		}
		if len(req.ID) != 1 || req.ID[0] != 77 {
			t.Errorf("ID = %v, want [77]", req.ID)
		}
	})

	t.Run("Message.Delete with nil option defaults to revoke", func(t *testing.T) {
		c, inv := newSetup(t)
		msg := &types.Message{ID: 78, ChatID: 10}
		msg.SetBinder(c)

		if _, err := msg.Delete(nil); err != nil {
			t.Fatalf("msg.Delete(nil) error: %v", err)
		}
		req, ok := inv.lastCall().(*tg.MessagesDeleteMessagesRequest)
		if !ok || !req.Revoke {
			t.Fatalf("msg.Delete(nil) request = %#v, want Revoke=true", inv.lastCall())
		}
	})

	t.Run("Message.Delete honors explicit Revoke=false", func(t *testing.T) {
		c, inv := newSetup(t)
		msg := &types.Message{ID: 79, ChatID: 10}
		msg.SetBinder(c)

		if _, err := msg.Delete(&params.DeleteMessages{Revoke: false}); err != nil {
			t.Fatalf("msg.Delete(Revoke:false) error: %v", err)
		}
		req, ok := inv.lastCall().(*tg.MessagesDeleteMessagesRequest)
		if !ok || req.Revoke {
			t.Fatalf("msg.Delete(Revoke:false) request = %#v, want Revoke=false", inv.lastCall())
		}
	})

	t.Run("Context.Delete defaults to revoke and honors false", func(t *testing.T) {
		c, inv := newSetup(t)
		ctx := &Context{
			Ctx:     context.Background(),
			Client:  c,
			Message: &types.Message{ID: 80, ChatID: 10},
		}

		if _, err := ctx.Delete(); err != nil {
			t.Fatalf("ctx.Delete() error: %v", err)
		}
		req, ok := inv.lastCall().(*tg.MessagesDeleteMessagesRequest)
		if !ok || !req.Revoke {
			t.Fatalf("ctx.Delete() request = %#v, want Revoke=true", inv.lastCall())
		}

		if _, err := ctx.Delete(&params.DeleteMessages{Revoke: false}); err != nil {
			t.Fatalf("ctx.Delete(Revoke:false) error: %v", err)
		}
		req, ok = inv.lastCall().(*tg.MessagesDeleteMessagesRequest)
		if !ok || req.Revoke {
			t.Fatalf("ctx.Delete(Revoke:false) request = %#v, want Revoke=false", inv.lastCall())
		}
	})

	t.Run("CallbackQuery.Delete defaults to revoke", func(t *testing.T) {
		c, inv := newSetup(t)
		cb := &types.CallbackQuery{ChatID: 10, MessageID: 81}
		cb.SetBinder(c)

		if _, err := cb.Delete(); err != nil {
			t.Fatalf("cb.Delete() error: %v", err)
		}
		req, ok := inv.lastCall().(*tg.MessagesDeleteMessagesRequest)
		if !ok || !req.Revoke {
			t.Fatalf("cb.Delete() request = %#v, want Revoke=true", inv.lastCall())
		}
		if len(req.ID) != 1 || req.ID[0] != 81 {
			t.Errorf("ID = %v, want [81]", req.ID)
		}
	})
}

func TestEditMessageCaptionShowCaptionAbove(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	for name, tc := range map[string]struct {
		opt  *params.EditMessage
		want bool
	}{
		"default":               {&params.EditMessage{}, false},
		"InvertMedia":           {&params.EditMessage{InvertMedia: true}, true},
		"ShowCaptionAboveMedia": {&params.EditMessage{ShowCaptionAboveMedia: true}, true},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := c.EditMessageCaption(context.Background(), 10, 55, "caption", tc.opt); err != nil {
				t.Fatalf("EditMessageCaption() error: %v", err)
			}
			req, ok := inv.lastCall().(*tg.MessagesEditMessageRequest)
			if !ok {
				t.Fatalf("expected MessagesEditMessageRequest, got %T", inv.lastCall())
			}
			if req.InvertMedia != tc.want || req.Flags.Has(16) != tc.want {
				t.Errorf("InvertMedia = %t, flag 16 = %t, want %t", req.InvertMedia, req.Flags.Has(16), tc.want)
			}
		})
	}
}

func TestEditMessageCaptionSortsEntities(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})

	_, err := c.EditMessageCaption(context.Background(), 10, 55, "bold italic", &params.EditMessage{
		Entities: []tg.MessageEntityClass{
			&tg.MessageEntityItalic{Offset: 5, Length: 6},
			&tg.MessageEntityBold{Offset: 0, Length: 4},
		},
	})
	if err != nil {
		t.Fatalf("EditMessageCaption() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesEditMessageRequest)
	if !ok {
		t.Fatalf("expected MessagesEditMessageRequest, got %T", inv.lastCall())
	}
	if len(req.Entities) != 2 {
		t.Fatalf("got %d entities, want 2", len(req.Entities))
	}
	if _, ok := req.Entities[0].(*tg.MessageEntityBold); !ok {
		t.Errorf("first entity = %T, want the one with the lowest offset", req.Entities[0])
	}
}
