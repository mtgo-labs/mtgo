package telegram

import (
	"testing"

	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

func TestParseSharedWidgetQuery_AndBoundAnswer(t *testing.T) {
	b := &mockWidgetBinder{}
	q := types.ParseSharedWidgetQuery(&tg.UpdateBotWidgetCopyQuery{
		QueryID:   6,
		UserID:    10,
		Data:      []byte("ask"),
		WidgetID:  78,
		QueryType: &tg.WidgetQueryTypeData{},
	})
	if q == nil {
		t.Fatal("ParseSharedWidgetQuery() = nil")
	}
	if q.ID != 6 || q.UserID != 10 || q.WidgetID != 78 {
		t.Fatalf("query = %#v", q)
	}

	q.SetBinder(b)
	if err := q.Answer("done"); err != nil {
		t.Fatalf("Answer() error: %v", err)
	}
	if b.queryID != 6 || b.result != "done" {
		t.Errorf("answered = %d/%q", b.queryID, b.result)
	}
}

func TestClientToUpdateParsesSharedWidgetQuery(t *testing.T) {
	c, _ := NewClient(1, "hash", nil)
	rawUsers := []tg.UserClass{&tg.User{ID: 10, FirstName: "Ann"}}
	raw := &tg.UpdateBotWidgetCopyQuery{
		QueryID:   6,
		UserID:    10,
		Data:      []byte("ask"),
		WidgetID:  78,
		QueryType: &tg.WidgetQueryTypeData{},
	}

	upd := c.toUpdate(raw, buildUserMap(rawUsers), buildChatMap(nil), types.NewPeerMapFromClasses(rawUsers, nil))

	if upd.SharedWidgetQuery == nil {
		t.Fatal("SharedWidgetQuery is nil")
	}
	if upd.SharedWidgetQuery.ID != 6 || upd.SharedWidgetQuery.WidgetID != 78 {
		t.Fatalf("query = %#v", upd.SharedWidgetQuery)
	}
	if upd.SharedWidgetQuery.FromUser == nil || upd.SharedWidgetQuery.FromUser.ID != 10 {
		t.Fatalf("FromUser = %+v", upd.SharedWidgetQuery.FromUser)
	}
}

func TestClientToUpdateParsesMessageGenerationStopped(t *testing.T) {
	c, _ := NewClient(1, "hash", nil)
	rawUsers := []tg.UserClass{&tg.User{ID: 10, FirstName: "Ann"}}
	raw := &tg.UpdateUserTyping{
		UserID:   10,
		TopMsgID: 7,
		Action:   &tg.SendMessageStopDraftAction{RandomID: 42},
	}

	upd := c.toUpdate(raw, buildUserMap(rawUsers), buildChatMap(nil), types.NewPeerMapFromClasses(rawUsers, nil))

	if upd.MessageGenerationStopped == nil {
		t.Fatal("MessageGenerationStopped is nil")
	}
	stopped := upd.MessageGenerationStopped
	if stopped.Chat == nil || stopped.Chat.ID != 10 || stopped.Chat.Type != types.ChatTypePrivate {
		t.Fatalf("Chat = %+v", stopped.Chat)
	}
	if stopped.MessageThreadID != 7 || stopped.DraftID != 42 {
		t.Fatalf("stopped = %#v", stopped)
	}
}

func TestClientToUpdateParsesMessageGenerationStoppedInChannel(t *testing.T) {
	c, _ := NewClient(1, "hash", nil)
	rawChats := []tg.ChatClass{&tg.Channel{ID: 100, Title: "Chan"}}
	raw := &tg.UpdateChannelUserTyping{
		ChannelID: 100,
		TopMsgID:  9,
		Action:    &tg.SendMessageStopDraftAction{RandomID: 43},
	}

	upd := c.toUpdate(raw, buildUserMap(nil), buildChatMap(rawChats), types.NewPeerMapFromClasses(nil, rawChats))

	if upd.MessageGenerationStopped == nil {
		t.Fatal("MessageGenerationStopped is nil")
	}
	stopped := upd.MessageGenerationStopped
	if stopped.Chat == nil || stopped.Chat.ID != types.GetPeerID(&tg.PeerChannel{ChannelID: 100}) {
		t.Fatalf("Chat = %+v", stopped.Chat)
	}
	if stopped.MessageThreadID != 9 || stopped.DraftID != 43 {
		t.Fatalf("stopped = %#v", stopped)
	}
}

func TestClientToUpdateIgnoresPlainTyping(t *testing.T) {
	c, _ := NewClient(1, "hash", nil)
	raw := &tg.UpdateUserTyping{UserID: 10, Action: &tg.SendMessageTypingAction{}}

	upd := c.toUpdate(raw, buildUserMap(nil), buildChatMap(nil), types.NewPeerMapFromClasses(nil, nil))

	if upd.MessageGenerationStopped != nil {
		t.Fatalf("MessageGenerationStopped = %+v, want nil", upd.MessageGenerationStopped)
	}
}

func TestSharedWidgetQueryHandler(t *testing.T) {
	var received *types.SharedWidgetQuery
	h := NewSharedWidgetQueryHandler(func(_ *Client, q *types.SharedWidgetQuery) {
		received = q
	})
	if h.Check(&Update{}) {
		t.Error("expected false without a shared widget query")
	}
	upd := &Update{SharedWidgetQuery: &types.SharedWidgetQuery{ID: 6}}
	if !h.Check(upd) {
		t.Error("expected true with a shared widget query")
	}
	ctx := &Context{SharedWidgetQuery: upd.SharedWidgetQuery}
	h.Handle(ctx)
	if received == nil || received.ID != 6 {
		t.Fatalf("received = %+v", received)
	}
}

func TestMessageGenerationStoppedHandler(t *testing.T) {
	var received *types.MessageGenerationStopped
	h := NewMessageGenerationStoppedHandler(func(ctx *Context) {
		received = ctx.MessageGenerationStopped
	})
	if h.Check(&Update{}) {
		t.Error("expected false without a stopped-generation update")
	}
	upd := &Update{MessageGenerationStopped: &types.MessageGenerationStopped{DraftID: 42}}
	if !h.Check(upd) {
		t.Error("expected true with a stopped-generation update")
	}
	ctx := &Context{MessageGenerationStopped: upd.MessageGenerationStopped}
	h.Handle(ctx)
	if received == nil || received.DraftID != 42 {
		t.Fatalf("received = %+v", received)
	}
}

func TestRegisterSharedWidgetQueryAndStoppedGeneration(t *testing.T) {
	c, _ := NewClient(1, "hash", nil)

	h1 := c.OnSharedWidgetQuery(func(ctx *Context) {})
	if h1 == nil {
		t.Fatal("OnSharedWidgetQuery returned nil")
	}
	h2 := c.OnStoppedMessageGeneration(func(ctx *Context) {})
	if h2 == nil {
		t.Fatal("OnStoppedMessageGeneration returned nil")
	}
	if len(c.handlerDispatcher.handlers) == 0 {
		t.Error("handlers not registered")
	}
}
