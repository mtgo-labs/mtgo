package telegram

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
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

// TestCommandMentionNeverFetches checks that deciding whether a command is
// addressed to this client reads the cached user only. A restored session
// leaves that user partial until Me or GetMe is called, and a filter must not
// send users.getFullUser from update dispatch.
func TestCommandMentionNeverFetches(t *testing.T) {
	mock := &getMeMockInvoker{user: &tg.User{ID: 6946061806, Bot: true, Username: "my_bot"}}
	c, st := newPartialRestoreClient(t, mock)
	if err := st.SetIsBot(true); err != nil {
		t.Fatal(err)
	}
	if err := c.restoreAuthorizedUser(context.Background(), st, c.authGeneration.Load()); err != nil {
		t.Fatalf("restoreAuthorizedUser() error = %v", err)
	}

	// The user is partial: commands are accepted without asking the server.
	for _, text := range []string{"/start", "/start@my_bot", "/start@other_bot"} {
		if !dispatchMatches(c, Command("start"), text) {
			t.Errorf("%q did not match with a partial user", text)
		}
	}
	if calls := mock.calls.Load(); calls != 0 {
		t.Fatalf("filters sent %d users.getFullUser requests, want 0", calls)
	}

	// Once the profile is loaded, the addressee is checked.
	if _, err := c.GetMe(context.Background()); err != nil {
		t.Fatalf("GetMe() error = %v", err)
	}
	if dispatchMatches(c, Command("start"), "/start@other_bot") {
		t.Error("command addressed to another bot matched")
	}
	if !dispatchMatches(c, Command("start"), "/start@my_bot") {
		t.Error("command addressed to this bot did not match")
	}
}

func TestCheckNilUpdate(t *testing.T) {
	handlers := []Handler{
		NewRawUpdateHandler(func(*Context) {}),
		NewRawUpdateHandler(func(*Context) {}, Private),
		NewRawUpdateHandler(func(*tg.UpdateUserTyping) {}),
		NewMessageHandler(func(*Context) {}),
		NewMessageHandler(func(*Context) {}, Private),
		NewMessageHandler(func(*Context) {}, Command("start")),
	}
	for _, h := range handlers {
		if h.Check(nil) {
			t.Errorf("%T: Check(nil) = true, want false", h)
		}
	}
}

// Dispatch must not write to the update it is given. Under -race this fails
// if one update delivered by several dispatchers at once is mutated.
func TestDispatchConcurrentSameUpdate(t *testing.T) {
	c, _ := newClientWithMock(t)
	c.SetMe(&types.User{ID: 1, IsBot: true, Username: "MyBot"})
	upd := &Update{Message: &types.Message{ID: 1, Text: "/start@MyBot"}}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d := NewHandlerDispatcher()
			d.AddHandler(NewMessageHandler(func(*Context) {}, Command("start")))
			d.Dispatch(c, upd)
		}()
	}
	wg.Wait()
}

type clientAwareProbe struct {
	client *Client
	ctx    context.Context
}

func (h *clientAwareProbe) Check(*Update) bool { return false }
func (h *clientAwareProbe) Handle(*Context)    {}
func (h *clientAwareProbe) CheckWithClient(c *Client, ctx context.Context, _ *Update) bool {
	h.client, h.ctx = c, ctx
	return false
}

func TestFiltersGetDispatchContext(t *testing.T) {
	c, _ := newClientWithMock(t)
	c.updateConfig(func(cfg *Config) { cfg.HandlerTimeout = time.Minute })
	var filterClient *Client
	var filterCtx context.Context
	probe := &clientAwareProbe{}
	d := NewHandlerDispatcher()
	d.AddHandler(NewMessageHandler(func(*Context) {}, Create(func(cl *Client, fctx *Context) bool {
		filterClient, filterCtx = cl, fctx.Ctx
		return true
	})))
	d.AddHandler(probe)
	d.Dispatch(c, &Update{Message: &types.Message{ID: 1, Text: "x"}})

	got := map[string]struct {
		client *Client
		ctx    context.Context
	}{"built-in filter": {filterClient, filterCtx}, "custom handler": {probe.client, probe.ctx}}
	for name, tc := range got {
		if tc.client != c {
			t.Errorf("%s: client = %p, want the dispatching client", name, tc.client)
		}
		if _, ok := tc.ctx.Deadline(); !ok {
			t.Errorf("%s: context has no deadline from HandlerTimeout", name)
		}
	}
}
