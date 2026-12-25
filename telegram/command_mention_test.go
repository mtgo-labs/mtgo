package telegram

import (
	"testing"

	"github.com/mtgo-labs/mtgo/telegram/types"
)

// dispatchMatches reports whether a message handler using the filter runs for
// text when the update goes through the real dispatcher.
func dispatchMatches(c *Client, f Filter, text string) bool {
	matched := false
	d := NewHandlerDispatcher()
	d.AddHandler(NewMessageHandler(func(*Context) { matched = true }, f))
	d.Dispatch(c, &Update{Message: &types.Message{ID: 1, Text: text}})
	return matched
}

func TestCommandMention(t *testing.T) {
	c, _ := newClientWithMock(t)
	c.SetMe(&types.User{
		ID: 1, IsBot: true, Username: "MyBot",
		Usernames: []*types.Username{
			{Username: "extra_bot", Active: true},
			{Username: "retired_bot"},
		},
	})
	cases := []struct {
		text string
		want bool
	}{
		{"/start", true},
		{"/start arg", true},
		{"/start\narg", true},
		{"/start@MyBot", true},
		{"/start@mybot arg", true},
		{"/start@mybot\narg", true},
		{"/start@extra_bot", true},
		{"/start arg@other_bot", true},
		{"/start@other_bot", false},
		{"/start@other_bot arg", false},
		{"/start@mybot2", false},
		{"/start@retired_bot", false},
		{"/help@mybot", false},
	}
	filters := map[string]Filter{
		"Command":    Command("start"),
		"NewCommand": NewCommand([]string{"start"}, nil, false),
	}
	for name, f := range filters {
		for _, tc := range cases {
			t.Run(name+" "+tc.text, func(t *testing.T) {
				if got := dispatchMatches(c, f, tc.text); got != tc.want {
					t.Errorf("got %v, want %v", got, tc.want)
				}
			})
		}
	}
}

func TestCommandMentionWithoutKnownUsername(t *testing.T) {
	c, _ := newClientWithMock(t)
	c.SetMe(&types.User{ID: 1, IsBot: true})
	if !dispatchMatches(c, Command("start"), "/start@mybot") {
		t.Error("a bot that does not know its username must not drop addressed commands")
	}
}

func TestFiltersReceiveClient(t *testing.T) {
	c, _ := newClientWithMock(t)
	var got *Client
	hasCtx := false
	f := Create(func(client *Client, ctx *Context) bool {
		got, hasCtx = client, ctx.Ctx != nil
		return true
	})
	dispatchMatches(c, f, "hi")
	if got != c || !hasCtx {
		t.Errorf("message filter: client = %p, want %p, has context = %v", got, c, hasCtx)
	}

	got, hasCtx = nil, false
	d := NewHandlerDispatcher()
	d.AddHandler(NewRawUpdateHandler(func(*Context) {}, f))
	d.Dispatch(c, &Update{})
	if got != c || !hasCtx {
		t.Errorf("raw filter: client = %p, want %p, has context = %v", got, c, hasCtx)
	}
}

func TestCommandMentionUserAccountWithoutUsername(t *testing.T) {
	c, _ := newClientWithMock(t)
	c.SetMe(&types.User{ID: 1})
	if dispatchMatches(c, Command("start"), "/start@some_bot") {
		t.Error("a user account must not match a command addressed to a bot")
	}
}
