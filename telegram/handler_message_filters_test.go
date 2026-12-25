package telegram

import (
	"testing"

	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// TestMessageHandlersFilterTheirMessage checks that message filters look at
// the message of the update for every kind of message handler, and that the
// callback still sees it only under the field of its own kind.
func TestMessageHandlersFilterTheirMessage(t *testing.T) {
	user := &tg.PeerUser{UserID: 7}
	raw := &tg.Message{ID: 1, PeerID: user, FromID: user, Message: "/start"}

	kinds := []struct {
		name    string
		raw     tg.UpdateClass
		handler func(func(*Context), ...Filter) Handler
		field   func(*Context) *types.Message
	}{
		{"new", &tg.UpdateNewMessage{Message: raw},
			func(cb func(*Context), f ...Filter) Handler { return NewMessageHandler(cb, f...) },
			func(c *Context) *types.Message { return c.Message }},
		{"edited", &tg.UpdateEditMessage{Message: raw},
			func(cb func(*Context), f ...Filter) Handler { return NewEditedMessageHandler(cb, f...) },
			func(c *Context) *types.Message { return c.EditedMessage }},
		{"business", &tg.UpdateBotNewBusinessMessage{Message: raw},
			func(cb func(*Context), f ...Filter) Handler { return NewBusinessMessageHandler(cb, f...) },
			func(c *Context) *types.Message { return c.BusinessMessage }},
		{"edited business", &tg.UpdateBotEditBusinessMessage{Message: raw},
			func(cb func(*Context), f ...Filter) Handler { return NewEditedBusinessMessageHandler(cb, f...) },
			func(c *Context) *types.Message { return c.EditedBusinessMessage }},
	}
	filters := []struct {
		name   string
		filter Filter
		want   bool
	}{
		{"Private", Private, true},
		{"Private.Not", Private.Not(), false},
		{"Group", Group, false},
		{"HasText", HasText, true},
		{"Command", Command("start"), true},
		{"Command other", Command("help"), false},
		{"Regex", Regex("^/st"), true},
		{"Incoming", Incoming, true},
		{"User", User(7), true},
		{"User other", User(8), false},
		{"Chat", Chat(7), true},
		{"Photo", Photo, false},
	}

	client, _ := newClientWithMock(t)
	for _, k := range kinds {
		upd := client.toUpdate(k.raw, nil, nil, types.NewPeerMapFromClasses(nil, nil))
		for _, f := range filters {
			t.Run(k.name+"/"+f.name, func(t *testing.T) {
				fired := false
				d := NewHandlerDispatcher()
				d.AddHandler(k.handler(func(ctx *Context) {
					fired = true
					if msg := k.field(ctx); msg == nil || msg.Text != "/start" {
						t.Errorf("callback got message %+v", msg)
					}
					if k.name != "new" && ctx.Message != nil {
						t.Error("callback got the message as a new message")
					}
				}, f.filter))
				d.Dispatch(client, upd)
				if fired != f.want {
					t.Errorf("handler fired = %t, want %t", fired, f.want)
				}
			})
		}
	}
}

func TestBusinessMatchesEditedMessages(t *testing.T) {
	msg := &types.Message{ID: 1}
	for name, tc := range map[string]struct {
		ctx  *Context
		want bool
	}{
		"new":            {&Context{BusinessMessage: msg}, true},
		"edited":         {&Context{EditedBusinessMessage: msg}, true},
		"not a business": {&Context{Message: msg}, false},
	} {
		if got := Business(tc.ctx); got != tc.want {
			t.Errorf("%s: Business = %t, want %t", name, got, tc.want)
		}
	}
}
