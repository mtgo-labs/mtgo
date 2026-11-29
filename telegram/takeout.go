package telegram

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mtgo-labs/mtgo/tg"
	"github.com/mtgo-labs/mtgo/tgerr"
)

// ErrTakeoutUnavailable is returned when a takeout session is requested on a
// bot account: the takeout API exists for user accounts only.
var ErrTakeoutUnavailable = errors.New("telegram: takeout sessions are only available for user accounts")

// takeoutInitMaxAttempts bounds the account.initTakeoutSession attempts made
// to wait out a short TAKEOUT_INIT_DELAY.
const takeoutInitMaxAttempts = 3

// TakeoutInitDelayError is returned when Telegram refuses to initialize a
// takeout session until Delay has elapsed (TAKEOUT_INIT_DELAY). Retry after
// Delay; within the same client the remaining wait is reported without
// another request. Err is nil when no request was made.
type TakeoutInitDelayError struct {
	Delay time.Duration
	Err   error
}

func (e *TakeoutInitDelayError) Error() string {
	if e.Err == nil {
		return fmt.Sprintf("telegram: takeout session initialization delayed by server: retry in %s", e.Delay)
	}
	return fmt.Sprintf("telegram: takeout session initialization delayed by server (retry in %s): %v", e.Delay, e.Err)
}

func (e *TakeoutInitDelayError) Unwrap() error { return e.Err }

// TakeoutOptions selects the data a takeout session may export. Telegram
// requires the flags to match what will be exported, so narrow them only
// when the export skips that data. The zero value exports everything.
type TakeoutOptions struct {
	// Contacts enables the contact list.
	Contacts bool
	// MessageUsers enables private chats with users and bots.
	MessageUsers bool
	// MessageChats enables basic groups.
	MessageChats bool
	// MessageMegagroups enables supergroups.
	MessageMegagroups bool
	// MessageChannels enables channels.
	MessageChannels bool
	// Files enables downloading media, profile pictures and stories, for
	// files no larger than FileMaxSize.
	Files bool
	// FileMaxSize is the largest file size Files will download, in bytes.
	// When Files is set and this is 0, DefaultTakeoutOptions.FileMaxSize is
	// used.
	FileMaxSize int64
}

// DefaultTakeoutOptions is what a zero TakeoutOptions resolves to: every data
// type, files up to 4000 MiB.
var DefaultTakeoutOptions = TakeoutOptions{
	Contacts:          true,
	MessageUsers:      true,
	MessageChats:      true,
	MessageMegagroups: true,
	MessageChannels:   true,
	Files:             true,
	FileMaxSize:       4000 << 20,
}

func (o TakeoutOptions) resolved() TakeoutOptions {
	if o == (TakeoutOptions{}) {
		return DefaultTakeoutOptions
	}
	if o.Files && o.FileMaxSize <= 0 {
		o.FileMaxSize = DefaultTakeoutOptions.FileMaxSize
	}
	return o
}

func (o TakeoutOptions) request() *tg.AccountInitTakeoutSessionRequest {
	o = o.resolved()
	req := &tg.AccountInitTakeoutSessionRequest{
		Contacts:          o.Contacts,
		MessageUsers:      o.MessageUsers,
		MessageChats:      o.MessageChats,
		MessageMegagroups: o.MessageMegagroups,
		MessageChannels:   o.MessageChannels,
		Files:             o.Files,
		FileMaxSize:       o.FileMaxSize,
	}
	req.SetFlags()
	return req
}

// takeoutManager owns the client's takeout session. id is read on the RPC hot
// path without locking; every other field is guarded by mu.
type takeoutManager struct {
	id atomic.Int64 // active takeout session id; 0 when none

	mu         sync.Mutex
	wanted     bool          // Config.Takeout on a user account: initialize the session on first use
	finished   bool          // FinishTakeoutSession completed; never re-initialize implicitly
	delayUntil time.Time     // TAKEOUT_INIT_DELAY: do not request a session before this instant
	ready      chan struct{} // non-nil while an initialization is in flight
}

// takeoutExempt reports whether a query is never wrapped in invokeWithTakeout:
// the session bootstrap itself, connection upkeep the library sends on its
// own, authorization transfers for auxiliary DC sessions, and queries the
// caller already wrapped.
func takeoutExempt(input tg.TLObject) bool {
	switch input.ConstructorID() {
	case tg.InvokeWithTakeoutTypeID,
		tg.AccountInitTakeoutSessionTypeID,
		tg.InvokeWithLayerTypeID,
		tg.InitConnectionTypeID,
		tg.HelpGetConfigTypeID,
		tg.AuthExportAuthorizationTypeID,
		tg.AuthImportAuthorizationTypeID,
		tg.AuthBindTempAuthKeyTypeID:
		return true
	}
	return false
}

// takeoutQueryID returns the takeout session id input must be wrapped with,
// or 0 to send it plain. Under Config.Takeout the session is established on
// first use, so its initialization errors surface on the caller's RPC.
func (c *Client) takeoutQueryID(ctx context.Context, cfg Config, input tg.TLObject) (int64, error) {
	if !cfg.Takeout && c.takeout.id.Load() == 0 {
		return 0, nil
	}
	if takeoutExempt(input) {
		return 0, nil
	}
	if id := c.takeout.id.Load(); id != 0 {
		return id, nil
	}
	// Config.Takeout with no active session: a session the caller finished
	// runs plain; otherwise the session is initialized now. Bots never get
	// here (wanted stays false) and an unauthorized client is let through by
	// startTakeoutSession so the login flow can proceed.
	c.takeout.mu.Lock()
	implicit := c.takeout.wanted && !c.takeout.finished
	c.takeout.mu.Unlock()
	if !implicit {
		return 0, nil
	}
	// The RPC is nested inside the session's own initialization — issued by an
	// invoker middleware on that call's context. It must not wait for the
	// initialization it is part of, so it runs plain.
	if ctx != nil && ctx.Value(takeoutBootstrap{}) != nil {
		return 0, nil
	}
	if _, err := c.startTakeoutSession(ctx, cfg.TakeoutOptions, true); err != nil {
		return 0, err
	}
	return c.takeout.id.Load(), nil
}

// takeoutBootstrap marks the context of the account.initTakeoutSession round
// trip. See takeoutQueryID.
type takeoutBootstrap struct{}

// armTakeout implements Config.Takeout once a connection is authorized: the
// session is initialized eagerly so exports can start with the first call.
// Failing here does not fail the connection; the first API call retries and
// reports the error to its caller.
func (c *Client) armTakeout() {
	if c.config().BotToken != "" || c.IsBot() {
		c.Log.Debug("takeout: ignored for bot accounts")
		return
	}
	c.takeout.mu.Lock()
	c.takeout.wanted = true
	// An initialization is already running on some caller's behalf: it may
	// itself be waiting for this connection to finish, so never wait on it.
	alreadyRunning := c.takeout.ready != nil || c.takeout.id.Load() != 0 ||
		c.takeout.finished || !c.isAuthorized()
	c.takeout.mu.Unlock()
	if alreadyRunning {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), c.config().ReqTimeout)
	defer cancel()
	if _, err := c.startTakeoutSession(ctx, c.config().TakeoutOptions, false); err != nil {
		var delayErr *TakeoutInitDelayError
		if errors.As(err, &delayErr) {
			c.Log.Warnf("takeout session: server requires a %s wait; API calls fail until then", delayErr.Delay)
		} else {
			c.Log.Warnf("takeout session: %v (retried on first API call)", err)
		}
	}
}

// StartTakeoutSession initializes a takeout session for data export and
// activates it on this client: every subsequent API call, file downloads
// included, is wrapped in invokeWithTakeout. It returns the session already
// active when there is one, so an interrupted export continues in the same
// session.
//
// Only user accounts can use takeout. When Telegram defers the session
// (TAKEOUT_INIT_DELAY), waits no longer than Config.SleepThreshold are slept
// through; anything longer returns a *TakeoutInitDelayError carrying Delay.
//
// Call FinishTakeoutSession when the export ends. A session is never finished
// implicitly.
//
// Example:
//
//	if _, err := client.StartTakeoutSession(ctx, telegram.TakeoutOptions{MessageUsers: true}); err != nil {
//		var delay *telegram.TakeoutInitDelayError
//		if errors.As(err, &delay) {
//			log.Printf("export available in %s", delay.Delay)
//		}
//		return err
//	}
//	defer client.FinishTakeoutSession(ctx, true)
//	history, err := client.GetChatHistory(ctx, chatID, 100, 0)
func (c *AccountMethods) StartTakeoutSession(ctx context.Context, opts TakeoutOptions) (*tg.AccountTakeout, error) {
	if err := c.ensureConnectedContext(ctx); err != nil {
		return nil, err
	}
	return c.startTakeoutSession(ctx, opts, false)
}

// TakeoutSessionID returns the id of the active takeout session, or 0 when
// no session is active.
func (c *AccountMethods) TakeoutSessionID() int64 {
	return c.takeout.id.Load()
}

// FinishTakeoutSession terminates the active takeout session with
// account.finishTakeoutSession, wrapped in invokeWithTakeout as the API
// requires. Pass true when the export completed and false to abort it. The
// client sends plain queries again afterwards. It is a no-op when no session
// is active, and a failed call leaves the session active so it can be
// retried.
//
// Example:
//
//	if err := client.FinishTakeoutSession(ctx, true); err != nil {
//		log.Printf("finish takeout: %v", err)
//	}
func (c *AccountMethods) FinishTakeoutSession(ctx context.Context, success bool) error {
	if err := c.ensureConnectedContext(ctx); err != nil {
		return err
	}
	c.takeout.mu.Lock()
	defer c.takeout.mu.Unlock()
	if c.takeout.id.Load() == 0 {
		return nil
	}

	req := &tg.AccountFinishTakeoutSessionRequest{Success: success}
	req.SetFlags()
	_, err := c.Raw().AccountFinishTakeoutSession(ctx, req)
	if err != nil && !tgerr.Is(err, tgerr.ErrTakeoutInvalid) {
		return fmt.Errorf("finish takeout session: %w", err)
	}
	c.clearTakeoutLocked()
	return nil
}

// clearTakeoutLocked deactivates the session and records that it ended. The
// caller must hold takeout.mu.
func (c *Client) clearTakeoutLocked() {
	c.takeout.id.Store(0)
	c.takeout.finished = true
	c.takeout.delayUntil = time.Time{}
}

// resetTakeout drops the active session once the account's authorization has
// ended. Config.Takeout stays armed for the next sign-in.
func (c *Client) resetTakeout() {
	c.takeout.mu.Lock()
	defer c.takeout.mu.Unlock()
	c.takeout.id.Store(0)
	c.takeout.finished = false
	c.takeout.delayUntil = time.Time{}
}

// startTakeoutSession establishes the takeout session, or returns the one
// already active. Concurrent callers share a single in-flight
// account.initTakeoutSession; a failed attempt is retried by the next caller.
// With lazy set, an unauthorized client yields (nil, nil) so the login flow
// can proceed; otherwise its RPC error is returned.
func (c *Client) startTakeoutSession(ctx context.Context, opts TakeoutOptions, lazy bool) (*tg.AccountTakeout, error) {
	for {
		c.takeout.mu.Lock()
		if id := c.takeout.id.Load(); id != 0 {
			c.takeout.mu.Unlock()
			return &tg.AccountTakeout{ID: id}, nil
		}
		if inflight := c.takeout.ready; inflight != nil {
			c.takeout.mu.Unlock()
			select {
			case <-inflight:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			continue
		}
		c.takeout.ready = make(chan struct{})
		delayUntil := c.takeout.delayUntil
		c.takeout.mu.Unlock()

		result, err := c.initTakeoutSession(ctx, opts, delayUntil, lazy)

		c.takeout.mu.Lock()
		close(c.takeout.ready)
		c.takeout.ready = nil
		if result != nil {
			c.takeout.finished = false
			c.takeout.id.Store(result.ID)
		}
		c.takeout.mu.Unlock()
		return result, err
	}
}

// initTakeoutSession performs the account.initTakeoutSession round trips.
// The caller holds the takeoutManager in-flight token and no lock.
func (c *Client) initTakeoutSession(ctx context.Context, opts TakeoutOptions, delayUntil time.Time, lazy bool) (*tg.AccountTakeout, error) {
	if !lazy && (c.config().BotToken != "" || c.IsBot()) {
		return nil, ErrTakeoutUnavailable
	}
	if remaining := time.Until(delayUntil); remaining > 0 {
		return nil, &TakeoutInitDelayError{Delay: remaining}
	}

	// Tag the round trip so a middleware's own RPCs on its context run plain
	// rather than wait on the initialization they are nested in.
	if ctx != nil {
		ctx = context.WithValue(ctx, takeoutBootstrap{}, true)
	}
	req := opts.request()
	for attempt := 1; ; attempt++ {
		result, err := c.Raw().AccountInitTakeoutSession(ctx, req)
		if err == nil {
			return result, nil
		}
		if lazy && tgerr.IsCode(err, 401) {
			// Not signed in yet: the caller's query runs plain and the next
			// API call initializes the session.
			return nil, nil
		}
		delay, ok := tgerr.AsTakeoutInitDelay(err)
		if !ok {
			return nil, err
		}
		c.takeout.mu.Lock()
		c.takeout.delayUntil = time.Now().Add(delay)
		c.takeout.mu.Unlock()
		// A short delay is waited out here under the flood-wait policy
		// (Config.SleepThreshold); a long one is handed to the caller.
		if delay > c.config().SleepThreshold || attempt >= takeoutInitMaxAttempts {
			return nil, &TakeoutInitDelayError{Delay: delay, Err: err}
		}
		c.Log.Warnf("takeout session: server asked to wait %s; retrying", delay)
		if waitErr := sleepCtx(ctx, delay); waitErr != nil {
			return nil, &TakeoutInitDelayError{Delay: delay, Err: waitErr}
		}
	}
}
