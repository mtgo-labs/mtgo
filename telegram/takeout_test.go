package telegram

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/mtgo-labs/mtgo/tg"
	"github.com/mtgo-labs/mtgo/tgerr"
)

// takeoutScriptInvoker answers each RPC with the next scripted step and fails
// the test on any call beyond the script, so a test asserts exactly how many
// round trips a flow made.
type takeoutScriptInvoker struct {
	mu     sync.Mutex
	t      testing.TB
	script []func(tg.TLObject) (tg.TLObject, error)
	calls  []tg.TLObject
}

func (s *takeoutScriptInvoker) RPCInvoke(_ context.Context, input tg.TLObject, _ func(*tg.Reader) (tg.TLObject, error)) (tg.TLObject, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, input)
	if len(s.script) == 0 {
		s.t.Fatalf("unexpected RPC %T", input)
		return nil, nil
	}
	step := s.script[0]
	s.script = s.script[1:]
	return step(input)
}

func (s *takeoutScriptInvoker) RPCInvokeRaw(context.Context, tg.TLObject) ([]byte, error) {
	s.t.Fatal("unexpected raw RPC")
	return nil, nil
}

func (s *takeoutScriptInvoker) callCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.calls)
}

func newTakeoutClient(t testing.TB, cfg *Config, script ...func(tg.TLObject) (tg.TLObject, error)) (*Client, *takeoutScriptInvoker) {
	t.Helper()
	c, err := NewClient(1, "hash", cfg)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	c.state.setConnected(true)
	inv := &takeoutScriptInvoker{t: t, script: script}
	c.testInvoker = inv
	return c, inv
}

// answering returns a step that asserts the constructor it is called with.
func answering(t testing.TB, constructorID uint32, result tg.TLObject) func(tg.TLObject) (tg.TLObject, error) {
	return func(input tg.TLObject) (tg.TLObject, error) {
		if input.ConstructorID() != constructorID {
			t.Fatalf("RPC constructor = %#x, want %#x (%T)", input.ConstructorID(), constructorID, input)
		}
		return result, nil
	}
}

func initTakeoutResult(t testing.TB, id int64) func(tg.TLObject) (tg.TLObject, error) {
	return answering(t, tg.AccountInitTakeoutSessionTypeID, &tg.AccountTakeout{ID: id})
}

func TestTakeoutOptionsRequest(t *testing.T) {
	tests := []struct {
		name      string
		opts      TakeoutOptions
		wantFlags []int
		wantMax   int64
	}{
		{name: "zero value exports everything", opts: TakeoutOptions{}, wantFlags: []int{0, 1, 2, 3, 4, 5}, wantMax: DefaultTakeoutOptions.FileMaxSize},
		{name: "single data type", opts: TakeoutOptions{MessageUsers: true}, wantFlags: []int{1}},
		{name: "files default to the largest size", opts: TakeoutOptions{Files: true}, wantFlags: []int{5}, wantMax: DefaultTakeoutOptions.FileMaxSize},
		{name: "explicit size", opts: TakeoutOptions{MessageChats: true, Files: true, FileMaxSize: 2048}, wantFlags: []int{2, 5}, wantMax: 2048},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := tt.opts.request()
			if req.ConstructorID() != tg.AccountInitTakeoutSessionTypeID {
				t.Fatalf("request constructor = %#x", req.ConstructorID())
			}
			for bit := range 6 {
				if want := slices.Contains(tt.wantFlags, bit); req.Flags.Has(bit) != want {
					t.Errorf("flag %d = %v, want %v", bit, req.Flags.Has(bit), want)
				}
			}
			if req.Flags.Has(5) && req.FileMaxSize != tt.wantMax {
				t.Errorf("FileMaxSize = %d, want %d", req.FileMaxSize, tt.wantMax)
			}
		})
	}
}

func TestStartTakeoutSessionActivatesAndResumes(t *testing.T) {
	c, inv := newTakeoutClient(t, nil, initTakeoutResult(t, 42))

	session, err := c.StartTakeoutSession(t.Context(), TakeoutOptions{MessageUsers: true})
	if err != nil {
		t.Fatalf("StartTakeoutSession: %v", err)
	}
	if session.ID != 42 || c.TakeoutSessionID() != 42 {
		t.Fatalf("session = %+v, TakeoutSessionID = %d, want 42", session, c.TakeoutSessionID())
	}
	req, ok := inv.calls[0].(*tg.AccountInitTakeoutSessionRequest)
	if !ok || !req.Flags.Has(1) || req.Flags.Has(0) || req.Flags.Has(5) {
		t.Fatalf("init request = %+v, want message_users only", inv.calls[0])
	}

	// The active session is returned as is: resuming costs no round trip.
	again, err := c.StartTakeoutSession(t.Context(), TakeoutOptions{})
	if err != nil || again.ID != 42 || inv.callCount() != 1 {
		t.Fatalf("second StartTakeoutSession = %+v, %v after %d calls, want the same session without a round trip", again, err, inv.callCount())
	}
}

func TestStartTakeoutSessionRejectsBots(t *testing.T) {
	// No script: any RPC fails the test.
	c, _ := newTakeoutClient(t, &Config{BotToken: "123:abc"})
	if _, err := c.StartTakeoutSession(t.Context(), TakeoutOptions{}); !errors.Is(err, ErrTakeoutUnavailable) {
		t.Fatalf("StartTakeoutSession = %v, want ErrTakeoutUnavailable", err)
	}
}

func TestTakeoutInitDelayIsTypedAndRemembered(t *testing.T) {
	c, inv := newTakeoutClient(t, nil, func(tg.TLObject) (tg.TLObject, error) {
		return nil, tgerr.New(400, "TAKEOUT_INIT_DELAY_3600")
	})

	_, err := c.StartTakeoutSession(t.Context(), TakeoutOptions{})
	var delayErr *TakeoutInitDelayError
	if !errors.As(err, &delayErr) || delayErr.Delay != time.Hour {
		t.Fatalf("StartTakeoutSession = %v, want *TakeoutInitDelayError of 1h", err)
	}
	if !tgerr.IsTakeoutInitDelay(err) {
		t.Fatalf("error %v does not unwrap to the TAKEOUT_INIT_DELAY RPC error", err)
	}

	// The server's deadline is remembered: the next attempt fails locally
	// with the remaining wait and costs no round trip.
	_, err = c.StartTakeoutSession(t.Context(), TakeoutOptions{})
	if !errors.As(err, &delayErr) || delayErr.Err != nil {
		t.Fatalf("second StartTakeoutSession = %v, want a local *TakeoutInitDelayError", err)
	}
	if delayErr.Delay <= 59*time.Minute || delayErr.Delay > time.Hour {
		t.Fatalf("remaining delay = %s, want within (59m, 1h]", delayErr.Delay)
	}
	if c.TakeoutSessionID() != 0 || inv.callCount() != 1 {
		t.Fatalf("session id = %d after %d calls, want none after 1 call", c.TakeoutSessionID(), inv.callCount())
	}
}

func TestTakeoutInitDelayShortWaitIsSleptThrough(t *testing.T) {
	var slept []time.Duration
	withInstantSleep(t, &slept, func() {
		c, inv := newTakeoutClient(t, nil,
			func(tg.TLObject) (tg.TLObject, error) { return nil, tgerr.New(400, "TAKEOUT_INIT_DELAY_5") },
			initTakeoutResult(t, 7),
		)
		session, err := c.StartTakeoutSession(t.Context(), TakeoutOptions{})
		if err != nil || session.ID != 7 {
			t.Fatalf("StartTakeoutSession = %+v, %v, want session 7", session, err)
		}
		if !slices.Equal(slept, []time.Duration{5 * time.Second}) || inv.callCount() != 2 {
			t.Fatalf("slept %v after %d calls, want one 5s sleep and 2 calls", slept, inv.callCount())
		}
	})
}

func TestTakeoutInitDelayStopsRetrying(t *testing.T) {
	delay := func(tg.TLObject) (tg.TLObject, error) { return nil, tgerr.New(400, "TAKEOUT_INIT_DELAY_1") }
	withInstantSleep(t, nil, func() {
		c, inv := newTakeoutClient(t, nil, delay, delay, delay)
		_, err := c.StartTakeoutSession(t.Context(), TakeoutOptions{})
		var delayErr *TakeoutInitDelayError
		if !errors.As(err, &delayErr) || inv.callCount() != takeoutInitMaxAttempts {
			t.Fatalf("StartTakeoutSession = %v after %d calls, want a typed delay error after %d attempts", err, inv.callCount(), takeoutInitMaxAttempts)
		}
	})
}

func TestFinishTakeoutSession(t *testing.T) {
	t.Run("completes the active session", func(t *testing.T) {
		c, inv := newTakeoutClient(t, nil, func(input tg.TLObject) (tg.TLObject, error) {
			req, ok := input.(*tg.AccountFinishTakeoutSessionRequest)
			if !ok || !req.Flags.Has(0) {
				t.Fatalf("finish request = %+v, want account.finishTakeoutSession with success", input)
			}
			return &tg.BoolTrue{}, nil
		})
		c.takeout.id.Store(42)

		if err := c.FinishTakeoutSession(t.Context(), true); err != nil {
			t.Fatalf("FinishTakeoutSession: %v", err)
		}
		if c.TakeoutSessionID() != 0 {
			t.Fatalf("session id = %d after finish, want 0", c.TakeoutSessionID())
		}
		// No session left: a second finish is a no-op without a round trip.
		if err := c.FinishTakeoutSession(t.Context(), true); err != nil || inv.callCount() != 1 {
			t.Fatalf("second FinishTakeoutSession = %v after %d calls, want no-op", err, inv.callCount())
		}
	})

	t.Run("failure keeps the session for a retry", func(t *testing.T) {
		c, _ := newTakeoutClient(t, nil, func(tg.TLObject) (tg.TLObject, error) { return nil, errors.New("boom") })
		c.takeout.id.Store(42)
		if err := c.FinishTakeoutSession(t.Context(), true); err == nil {
			t.Fatal("FinishTakeoutSession succeeded against a failing transport")
		}
		if c.TakeoutSessionID() != 42 {
			t.Fatalf("session id = %d after a failed finish, want 42", c.TakeoutSessionID())
		}
	})

	t.Run("an already invalid session counts as finished", func(t *testing.T) {
		c, _ := newTakeoutClient(t, nil, func(tg.TLObject) (tg.TLObject, error) {
			return nil, tgerr.New(400, "TAKEOUT_INVALID")
		})
		c.takeout.id.Store(42)
		if err := c.FinishTakeoutSession(t.Context(), true); err != nil || c.TakeoutSessionID() != 0 {
			t.Fatalf("FinishTakeoutSession = %v, session id = %d, want nil and 0", err, c.TakeoutSessionID())
		}
	})
}

func TestTakeoutQueryID(t *testing.T) {
	history := &tg.MessagesGetHistoryRequest{Peer: &tg.InputPeerSelf{}}

	t.Run("no takeout configured", func(t *testing.T) {
		c, _ := newTakeoutClient(t, nil) // no script: any RPC fails the test
		for _, input := range []tg.TLObject{history, &tg.HelpGetConfigRequest{}} {
			if id, err := c.takeoutQueryID(t.Context(), c.config(), input); id != 0 || err != nil {
				t.Fatalf("takeoutQueryID(%T) = %d, %v, want 0, nil", input, id, err)
			}
		}
	})

	t.Run("active session", func(t *testing.T) {
		c, _ := newTakeoutClient(t, nil)
		c.takeout.id.Store(42)
		if id, err := c.takeoutQueryID(t.Context(), c.config(), history); id != 42 || err != nil {
			t.Fatalf("takeoutQueryID(history) = %d, %v, want 42", id, err)
		}
		for _, input := range []tg.TLObject{
			&tg.HelpGetConfigRequest{},
			&tg.AuthExportAuthorizationRequest{DCID: 4},
			&tg.AuthImportAuthorizationRequest{ID: 1, Bytes: []byte{1}},
			&tg.AccountInitTakeoutSessionRequest{},
			&tg.InvokeWithTakeoutRequest{TakeoutID: 7, Query: history},
		} {
			if id, err := c.takeoutQueryID(t.Context(), c.config(), input); id != 0 || err != nil {
				t.Fatalf("takeoutQueryID(%T) = %d, %v, want 0: connection upkeep is never wrapped", input, id, err)
			}
		}
	})

	t.Run("Config.Takeout initializes on first use", func(t *testing.T) {
		c, inv := newTakeoutClient(t, &Config{Takeout: true}, initTakeoutResult(t, 42))
		c.armTakeout()
		if c.TakeoutSessionID() != 0 {
			t.Fatal("session initialized before the account was authorized")
		}
		if id, err := c.takeoutQueryID(t.Context(), c.config(), history); id != 42 || err != nil {
			t.Fatalf("takeoutQueryID(history) = %d, %v, want the lazily initialized session", id, err)
		}
		if id, _ := c.takeoutQueryID(t.Context(), c.config(), history); id != 42 || inv.callCount() != 1 {
			t.Fatalf("second query: id %d after %d calls, want 42 after a single init", id, inv.callCount())
		}
	})

	t.Run("bot account runs plain", func(t *testing.T) {
		c, _ := newTakeoutClient(t, &Config{Takeout: true, BotToken: "123:abc"}) // no script
		c.armTakeout()
		if id, err := c.takeoutQueryID(t.Context(), c.config(), history); id != 0 || err != nil {
			t.Fatalf("takeoutQueryID = %d, %v, want 0 for a bot", id, err)
		}
	})

	t.Run("finished session runs plain", func(t *testing.T) {
		c, _ := newTakeoutClient(t, &Config{Takeout: true}) // no script
		c.armTakeout()
		c.takeout.mu.Lock()
		c.takeout.finished = true
		c.takeout.mu.Unlock()
		if id, err := c.takeoutQueryID(t.Context(), c.config(), history); id != 0 || err != nil {
			t.Fatalf("takeoutQueryID = %d, %v, want 0 after the session was finished", id, err)
		}
	})

	t.Run("unauthorized client runs plain", func(t *testing.T) {
		c, _ := newTakeoutClient(t, &Config{Takeout: true}, func(tg.TLObject) (tg.TLObject, error) {
			return nil, tgerr.New(401, "AUTH_KEY_UNREGISTERED")
		})
		c.armTakeout()
		if id, err := c.takeoutQueryID(t.Context(), c.config(), history); id != 0 || err != nil {
			t.Fatalf("takeoutQueryID = %d, %v, want 0 so the login flow can proceed", id, err)
		}
	})

	t.Run("other init failures reach the caller", func(t *testing.T) {
		c, _ := newTakeoutClient(t, &Config{Takeout: true}, func(tg.TLObject) (tg.TLObject, error) {
			return nil, errors.New("boom")
		})
		c.armTakeout()
		if _, err := c.takeoutQueryID(t.Context(), c.config(), history); err == nil {
			t.Fatal("takeoutQueryID hid the initialization failure")
		}
	})
}

func TestArmTakeoutInitializesOnceAuthorized(t *testing.T) {
	c, inv := newTakeoutClient(t, &Config{Takeout: true}, initTakeoutResult(t, 9))
	if !c.config().NoUpdates {
		t.Fatal("Config.Takeout does not imply NoUpdates")
	}
	st := NewMemoryStorage()
	if err := st.SetUserID(5); err != nil {
		t.Fatalf("SetUserID: %v", err)
	}
	c.storage = st

	c.armTakeout()
	if c.TakeoutSessionID() != 9 || inv.callCount() != 1 {
		t.Fatalf("session id = %d after %d calls, want 9 after one init", c.TakeoutSessionID(), inv.callCount())
	}
	// A reconnect re-arms the same session: the id stays valid, so no round trip.
	c.armTakeout()
	if c.TakeoutSessionID() != 9 || inv.callCount() != 1 {
		t.Fatalf("second armTakeout: session id %d after %d calls, want the kept session", c.TakeoutSessionID(), inv.callCount())
	}

	// Once finished, reconnecting must not start a new session on its own.
	c.takeout.mu.Lock()
	c.takeout.finished = true
	c.takeout.mu.Unlock()
	c.armTakeout()
	if c.TakeoutSessionID() != 9 || inv.callCount() != 1 {
		t.Fatal("a finished session was re-initialized implicitly")
	}
}

// The first API call can itself be what connects an AutoConnect client; the
// init it triggers then runs inside that connection's postConnect. Arming
// there must not wait on the init that is waiting for the connection.
func TestArmTakeoutNeverWaitsForInFlightInit(t *testing.T) {
	c, _ := newTakeoutClient(t, &Config{Takeout: true})
	st := NewMemoryStorage()
	if err := st.SetUserID(5); err != nil {
		t.Fatalf("SetUserID: %v", err)
	}
	c.storage = st
	c.takeout.ready = make(chan struct{})
	defer func() {
		c.takeout.mu.Lock()
		c.takeout.ready = nil
		c.takeout.mu.Unlock()
	}()

	done := make(chan struct{})
	go func() {
		c.armTakeout()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("armTakeout blocked on an in-flight initialization")
	}
}

func TestConfigTakeoutOptionsMerge(t *testing.T) {
	opts := TakeoutOptions{MessageChats: true}
	c, err := NewClient(1, "hash", &Config{Takeout: true, TakeoutOptions: opts})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if c.config().TakeoutOptions != opts {
		t.Fatalf("TakeoutOptions = %+v, want %+v", c.config().TakeoutOptions, opts)
	}

	plain, err := NewClient(1, "hash", &Config{})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if plain.config().NoUpdates {
		t.Fatal("NoUpdates set without takeout")
	}
}

func TestPrepareAPIQueryTakeoutNesting(t *testing.T) {
	cfg := Config{APIID: 1}
	query := &tg.MessagesGetHistoryRequest{Peer: &tg.InputPeerSelf{}}

	// First query on a connection: takeout sits inside the init envelope.
	prepared, initializesAPI := prepareAPIQuery(cfg, false, query, 7)
	layer, ok := prepared.(*tg.InvokeWithLayerRequest)
	if !ok || !initializesAPI {
		t.Fatalf("first query = %T (initializes=%v), want *tg.InvokeWithLayerRequest", prepared, initializesAPI)
	}
	init, ok := layer.Query.(*tg.InitConnectionRequest)
	if !ok {
		t.Fatalf("layer query = %T, want *tg.InitConnectionRequest", layer.Query)
	}
	takeout, ok := init.Query.(*tg.InvokeWithTakeoutRequest)
	if !ok || takeout.TakeoutID != 7 || takeout.Query != query {
		t.Fatalf("init query = %+v, want invokeWithTakeout 7 around the original query", init.Query)
	}

	// Identified connection: only the takeout wrapper.
	prepared, initializesAPI = prepareAPIQuery(cfg, true, query, 7)
	if takeout, ok = prepared.(*tg.InvokeWithTakeoutRequest); !ok || initializesAPI || takeout.TakeoutID != 7 || takeout.Query != query {
		t.Fatalf("identified query = %+v (initializes=%v), want bare invokeWithTakeout 7", prepared, initializesAPI)
	}

	// No session: untouched.
	if prepared, _ = prepareAPIQuery(cfg, true, query, 0); prepared != query {
		t.Fatalf("query without a session = %T, want the original", prepared)
	}

	// The documented split-range export puts the range inside the takeout.
	ranged := &tg.InvokeWithMessagesRangeRequest{Query: query}
	if prepared, _ = prepareAPIQuery(cfg, true, ranged, 7); prepared.(*tg.InvokeWithTakeoutRequest).Query != ranged {
		t.Fatalf("split-range query = %+v, want invokeWithTakeout around invokeWithMessagesRange", prepared)
	}
}

func TestConstructorOfUnwrapsTakeout(t *testing.T) {
	inner := &tg.MessagesGetHistoryRequest{}
	tests := map[string]tg.TLObject{
		"takeout only": &tg.InvokeWithTakeoutRequest{TakeoutID: 7, Query: inner},
		"layer and takeout": &tg.InvokeWithLayerRequest{
			Layer: tg.Layer,
			Query: &tg.InitConnectionRequest{Query: &tg.InvokeWithTakeoutRequest{TakeoutID: 7, Query: inner}},
		},
	}
	for name, query := range tests {
		if got := constructorOf(query); got != tg.MessagesGetHistoryTypeID {
			t.Errorf("%s: constructorOf = %#x, want messages.getHistory %#x", name, got, tg.MessagesGetHistoryTypeID)
		}
	}
}

// End to end through the session and transport: a takeout session started
// by hand wraps an export query on the wire, while the bootstrap and
// connection upkeep go out plain.
func TestTakeoutSessionWrapsQueriesOnTheWire(t *testing.T) {
	client, srv := newTestClient(1, "hash", Config{NoUpdates: true})
	defer srv.Close()
	defer client.Close()

	if err := client.Connect(5 * time.Second); err != nil {
		t.Fatalf("connect: %v", err)
	}
	srv.startRecording()
	var session tg.TLObject = &tg.AccountTakeout{ID: 42}
	srv.rpcResult.Store(&session)

	if _, err := client.StartTakeoutSession(t.Context(), TakeoutOptions{}); err != nil {
		t.Fatalf("StartTakeoutSession: %v", err)
	}
	waitForRequest(t, srv, tg.AccountInitTakeoutSessionTypeID, false)
	if client.TakeoutSessionID() != 42 {
		t.Fatalf("TakeoutSessionID = %d, want 42", client.TakeoutSessionID())
	}

	srv.clearRecorded()
	var messages tg.TLObject = &tg.MessagesMessages{}
	srv.rpcResult.Store(&messages)
	_, _ = client.Raw().MessagesGetHistory(t.Context(), &tg.MessagesGetHistoryRequest{Peer: &tg.InputPeerSelf{}})
	waitForRequest(t, srv, tg.InvokeWithTakeoutTypeID, false)

	srv.clearRecorded()
	_, _ = client.Raw().HelpGetConfig(t.Context())
	waitForRequest(t, srv, tg.HelpGetConfigTypeID, false)
}

// With Config.Takeout the session follows the account: once authorized, the
// first API call initializes it and every later call is wrapped.
func TestConfigTakeoutInitializesLazilyOnTheWire(t *testing.T) {
	client, srv := newTestClient(1, "hash", Config{Takeout: true})
	defer srv.Close()
	defer client.Close()

	if err := client.Connect(5 * time.Second); err != nil {
		t.Fatalf("connect: %v", err)
	}
	srv.startRecording()
	var session tg.TLObject = &tg.AccountTakeout{ID: 77}
	srv.rpcResult.Store(&session)

	_, _ = client.Raw().MessagesGetHistory(t.Context(), &tg.MessagesGetHistoryRequest{Peer: &tg.InputPeerSelf{}})
	waitForRequest(t, srv, tg.AccountInitTakeoutSessionTypeID, false)
	if client.TakeoutSessionID() != 77 {
		t.Fatalf("TakeoutSessionID = %d, want 77 after the first API call", client.TakeoutSessionID())
	}
	waitForRequest(t, srv, tg.InvokeWithTakeoutTypeID, false)
}

// sideEffectInvoker is an invoker middleware that, when it sees the takeout
// bootstrap request, first makes an RPC of its own on the same context.
type sideEffectInvoker struct{ next tg.Invoker }

func (s *sideEffectInvoker) RPCInvoke(ctx context.Context, input tg.TLObject, decode func(*tg.Reader) (tg.TLObject, error)) (tg.TLObject, error) {
	if _, ok := input.(*tg.AccountInitTakeoutSessionRequest); ok {
		// Not exempt from takeout wrapping, so it must be classified.
		_, _ = s.next.RPCInvoke(ctx, &tg.UsersGetUsersRequest{ID: []tg.InputUserClass{&tg.InputUserSelf{}}}, decode)
	}
	return s.next.RPCInvoke(ctx, input, decode)
}

func (s *sideEffectInvoker) RPCInvokeRaw(ctx context.Context, input tg.TLObject) ([]byte, error) {
	return s.next.RPCInvokeRaw(ctx, input)
}

func countRequests(srv *testServer, constructorID uint32) int {
	n := 0
	for _, r := range srv.recorded() {
		if r.constructor == constructorID {
			n++
		}
	}
	return n
}

// A middleware's own RPC, made while the session is being initialized, runs
// plain instead of waiting on the initialization it is nested in.
func TestTakeoutInitDoesNotWaitOnMiddlewareSideRPC(t *testing.T) {
	client, srv := newTestClient(1, "hash", Config{Takeout: true})
	defer srv.Close()
	defer client.Close()
	client.UseInvokerMiddleware(func(next tg.Invoker) tg.Invoker { return &sideEffectInvoker{next: next} })

	if err := client.Connect(5 * time.Second); err != nil {
		t.Fatalf("connect: %v", err)
	}
	srv.startRecording()
	var session tg.TLObject = &tg.AccountTakeout{ID: 5}
	srv.rpcResult.Store(&session)

	done := make(chan error, 1)
	go func() {
		_, err := client.StartTakeoutSession(t.Context(), TakeoutOptions{})
		done <- err
	}()
	waitForRequest(t, srv, tg.UsersGetUsersTypeID, false)
	waitForRequest(t, srv, tg.AccountInitTakeoutSessionTypeID, false)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("StartTakeoutSession: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("StartTakeoutSession waited on its own middleware's RPC")
	}
	if client.TakeoutSessionID() != 5 {
		t.Fatalf("TakeoutSessionID = %d, want 5", client.TakeoutSessionID())
	}
	if n := countRequests(srv, tg.AccountInitTakeoutSessionTypeID); n != 1 {
		t.Fatalf("%d init requests, want exactly 1", n)
	}
}
