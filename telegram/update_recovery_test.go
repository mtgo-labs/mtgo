package telegram

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mtgo-labs/mtgo/internal/storage"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
	"github.com/mtgo-labs/mtgo/tgerr"
)

// recordingUpdateStateStore is a MemoryStorage counting the writes that
// reach it.
type recordingUpdateStateStore struct {
	*MemoryStorage
	mu    sync.Mutex
	saves int
}

func (s *recordingUpdateStateStore) SaveUpdateState(state *storage.UpdateState) error {
	s.mu.Lock()
	s.saves++
	s.mu.Unlock()
	return s.MemoryStorage.SaveUpdateState(state)
}

func (s *recordingUpdateStateStore) SaveChannelUpdateState(state *storage.ChannelUpdateState) error {
	s.mu.Lock()
	s.saves++
	s.mu.Unlock()
	return s.MemoryStorage.SaveChannelUpdateState(state)
}

func (s *recordingUpdateStateStore) writes() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saves
}

// newStoredClient is a connected client keeping its update state in st, as
// postConnect sets it up.
func newStoredClient(t testing.TB, st storage.Storage) (*Client, *mockBotRPCInvoke) {
	t.Helper()
	c, _ := NewClient(1, "test", &Config{SessionName: "s"})
	c.state.setConnected(true)
	c.mu.Lock()
	c.storage = st
	c.mu.Unlock()
	mock := newMockBotRPCInvoke()
	c.testInvoker = mock
	return c, mock
}

// channelPTSIn returns the pts storage holds for a channel, 0 when none.
func channelPTSIn(t *testing.T, st storage.UpdateStateStore, channelID int64) int32 {
	t.Helper()
	got, err := st.LoadChannelUpdateState("s", channelID)
	if err != nil {
		t.Fatalf("load channel %d: %v", channelID, err)
	}
	if got == nil {
		return 0
	}
	return got.Pts
}

// seedEngine points the engine at a known state without going through the
// network.
func seedEngine(r *updateRecovery, pts, qts, date, seq int32) {
	r.mu.Lock()
	r.hasState = true
	r.state = storage.UpdateState{Pts: pts, Qts: qts, Date: date, Seq: seq}
	r.mu.Unlock()
}

func engineState(r *updateRecovery) storage.UpdateState {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.state
}

func TestUpdateRecoveryTracksPtsAndDetectsGaps(t *testing.T) {
	c, _ := newClientWithMock(t)
	r := c.updateRec
	seedEngine(r, 10, 0, 100, 1)

	// Contiguous advance applies silently.
	if r.trackPTS(12, 2) {
		t.Fatal("contiguous pts flagged as gap")
	}
	if got := engineState(r).Pts; got != 12 {
		t.Fatalf("pts = %d, want 12", got)
	}
	// Old/duplicate updates are ignored.
	if r.trackPTS(11, 1) {
		t.Fatal("old pts flagged as gap")
	}
	// A jump past the expected value is a gap.
	if !r.trackPTS(20, 2) {
		t.Fatal("pts jump not detected as gap")
	}

	// seq/date tracking: contiguous seq applies, a jump is a gap.
	if r.trackSeq(2, 101) {
		t.Fatal("contiguous seq flagged as gap")
	}
	if !r.trackSeq(9, 102) {
		t.Fatal("seq jump not detected as gap")
	}

	// qts advances one event at a time.
	if r.trackQTS(1) {
		t.Fatal("contiguous qts flagged as gap")
	}
	if !r.trackQTS(4) {
		t.Fatal("qts jump not detected as gap")
	}
}

func TestUpdateRecoveryTrackBatchDetectsGap(t *testing.T) {
	c, _ := newClientWithMock(t)
	r := c.updateRec
	seedEngine(r, 10, 0, 100, 1)

	// Simulate the receive hook seeing a batch whose first update jumps pts.
	r.trackBatch(&tg.Updates{
		Updates: []tg.UpdateClass{&tg.UpdateNewMessage{
			Message:  &tg.Message{ID: 5, PeerID: &tg.PeerUser{UserID: 1}},
			PTS:      15,
			PTSCount: 1,
		}},
		Seq:  2,
		Date: 101,
	})
	if got := engineState(r).Pts; got != 10 {
		t.Fatalf("pts advanced over a gap: %d", got)
	}

	// UpdatesTooLong always means "fetch the difference".
	if !r.trackUpdate(&tg.UpdatePTSChanged{}) {
		t.Fatal("updatePtsChanged not treated as resync signal")
	}
}

func TestUpdateRecoveryAppliesDifference(t *testing.T) {
	c, inv := newClientWithMock(t)
	r := c.updateRec
	seedEngine(r, 10, 0, 100, 1)

	page := &tg.UpdatesDifference{
		NewMessages: []tg.MessageClass{&tg.Message{
			ID:     7,
			PeerID: &tg.PeerUser{UserID: 55},
		}},
		OtherUpdates: []tg.UpdateClass{&tg.UpdateDeleteMessages{
			Messages: []int32{1, 2},
			PTS:      11,
		}},
		Users: []tg.UserClass{&tg.User{ID: 55, AccessHash: 9, Username: "recovered"}},
		State: &tg.UpdatesState{PTS: 12, Qts: 0, Date: 101, Seq: 2},
	}
	inv.setResult(tg.UpdatesGetDifferenceTypeID, page)
	inv.setResult(tg.UpdatesDifferenceEmptyTypeID, nil) // not used; safety

	// The second call (after the page) must report the state caught up: the
	// mock returns the same page, whose pts no longer moves → converge.
	r.pass()

	if got := engineState(r).Pts; got != 12 {
		t.Fatalf("pts = %d, want 12 after difference", got)
	}
	if got := engineState(r).Seq; got != 2 {
		t.Fatalf("seq = %d, want 2", got)
	}
	// The recovered message round-tripped through HandleUpdates: its user
	// fed the peer cache.
	if un := c.peersManager().LookupUsername(55); un != "recovered" {
		t.Fatalf("recovered user not ingested: username = %q", un)
	}
	if inv.callCount() < 2 {
		t.Fatalf("expected at least two getDifference calls, got %d", inv.callCount())
	}
}

func TestUpdateRecoveryTooLongFastForwards(t *testing.T) {
	c, inv := newClientWithMock(t)
	r := c.updateRec
	seedEngine(r, 10, 0, 100, 1)
	inv.setResult(tg.UpdatesGetDifferenceTypeID, &tg.UpdatesDifferenceTooLong{PTS: 5000})

	r.pass()
	if got := engineState(r).Pts; got != 5000 {
		t.Fatalf("pts = %d, want 5000 after tooLong", got)
	}
}

func TestUpdateRecoveryReseedsOnPersistentTimestampError(t *testing.T) {
	c, inv := newClientWithBotRPCMock(t)
	r := c.updateRec
	seedEngine(r, 10, 0, 100, 1)
	inv.setError(tg.UpdatesGetDifferenceTypeID, tgerr.New(400, "PERSISTENT_TIMESTAMP_OUTDATED"))
	inv.setResult(tg.UpdatesGetStateTypeID, &tg.UpdatesState{PTS: 77, Qts: 3, Date: 200, Seq: 5})
	inv.setResult(tg.UpdatesDifferenceEmptyTypeID, nil)

	err := r.recoverDifference(context.Background())
	if err != nil {
		t.Fatalf("recoverDifference: %v", err)
	}
	if got := engineState(r).Pts; got != 77 {
		t.Fatalf("pts = %d, want 77 after reseed", got)
	}
}

func TestUpdateRecoveryChannelGap(t *testing.T) {
	c, inv := newClientWithMock(t)
	r := c.updateRec
	seedEngine(r, 10, 0, 100, 1)

	const chID = int64(100)
	c.CachePeer(chID, &tg.InputPeerChannel{ChannelID: chID, AccessHash: 42})

	// First channel update starts tracking; the next one jumps.
	r.trackChannelPTS(chID, 5, 1)
	if !r.trackChannelPTS(chID, 9, 1) {
		t.Fatal("channel pts jump not detected")
	}

	inv.setResult(tg.UpdatesGetDifferenceTypeID, &tg.UpdatesDifferenceEmpty{})
	inv.setResult(tg.UpdatesGetChannelDifferenceTypeID, &tg.UpdatesChannelDifference{
		Final: true,
		PTS:   9,
		NewMessages: []tg.MessageClass{&tg.Message{
			ID:     3,
			PeerID: &tg.PeerChannel{ChannelID: chID},
		}},
		Users: []tg.UserClass{},
		Chats: []tg.ChatClass{},
	})

	if err := r.recoverAll(context.Background()); err != nil {
		t.Fatalf("recoverAll: %v", err)
	}
	if got := r.channelPTS(chID); got != 9 {
		t.Fatalf("channel pts = %d, want 9", got)
	}
	// The gap request addressed the cached channel with its access hash.
	last := inv.lastCall()
	req, ok := last.(*tg.UpdatesGetChannelDifferenceRequest)
	if !ok {
		t.Fatalf("last call = %T, want getChannelDifference", last)
	}
	if ch, ok := req.Channel.(*tg.InputChannel); !ok || ch.ChannelID != chID || ch.AccessHash != 42 {
		t.Fatalf("channel input = %+v, want channel 100 hash 42", req.Channel)
	}
}

func TestUpdateRecoveryAffectedMessagesMiddleware(t *testing.T) {
	c, _ := newClientWithMock(t)
	r := c.updateRec
	seedEngine(r, 10, 0, 100, 1)

	var next tg.Invoker = tg.InvokerFunc(func(context.Context, tg.TLObject, func(*tg.Reader) (tg.TLObject, error)) (tg.TLObject, error) {
		return &tg.MessagesAffectedMessages{PTS: 13, PTSCount: 3}, nil
	})
	inv := r.trackAffectedResponses()(next)
	res, err := inv.RPCInvoke(context.Background(), &tg.MessagesDeleteMessagesRequest{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := res.(*tg.MessagesAffectedMessages); !ok {
		t.Fatalf("result not passed through: %T", res)
	}
	if got := engineState(r).Pts; got != 13 {
		t.Fatalf("pts = %d, want 13 from affectedMessages", got)
	}
}

func TestUpdateRecoverySeedPrefersPersistedState(t *testing.T) {
	c, _ := newClientWithMock(t)
	r := c.updateRec
	seedEngine(r, 42, 1, 100, 3)

	// A server state older than the persisted one must not clobber it.
	r.seedFromServer(&tg.UpdatesState{PTS: 10, Qts: 0, Date: 99, Seq: 1})
	if got := engineState(r).Pts; got != 42 {
		t.Fatalf("persisted pts clobbered by server seed: %d", got)
	}
}

func TestUpdateRecoveryChannelDifferenceTooLong(t *testing.T) {
	c, inv := newClientWithMock(t)
	r := c.updateRec
	seedEngine(r, 10, 0, 100, 1)

	const chID = int64(200)
	c.CachePeer(chID, &tg.InputPeerChannel{ChannelID: chID, AccessHash: 7})
	r.mu.Lock()
	r.channels[chID] = 5
	r.pending[chID] = true
	r.mu.Unlock()

	inv.setResult(tg.UpdatesGetDifferenceTypeID, &tg.UpdatesDifferenceEmpty{})
	inv.setResult(tg.UpdatesGetChannelDifferenceTypeID, &tg.UpdatesChannelDifferenceTooLong{
		Timeout: 400,
		Messages: []tg.MessageClass{&tg.Message{
			ID:     9,
			PeerID: &tg.PeerChannel{ChannelID: chID},
		}},
		Users: []tg.UserClass{},
		Chats: []tg.ChatClass{},
	})

	if err := r.recoverAll(context.Background()); err != nil {
		t.Fatalf("recoverAll: %v", err)
	}
	if got := r.channelPTS(chID); got != 400 {
		t.Fatalf("channel pts = %d, want 400 after tooLong", got)
	}
}

// pushChannelMessage feeds a live message of channel 10 to the client.
func pushChannelMessage(c *Client, id, pts int32, text string) {
	c.processRawUpdate(&tg.Updates{
		Updates: []tg.UpdateClass{&tg.UpdateNewChannelMessage{
			Message: &tg.Message{
				ID:      id,
				Message: text,
				PeerID:  &tg.PeerChannel{ChannelID: 10},
				FromID:  &tg.PeerUser{UserID: 3},
			},
			PTS:      pts,
			PTSCount: 1,
		}},
	})
}

// countPings registers a handler counting the messages that say "ping".
func countPings(c *Client) *atomic.Int32 {
	var seen atomic.Int32
	c.OnMessage(func(ctx *Context, m *types.Message) { seen.Add(1) },
		func(ctx *Context) bool { return ctx.Message != nil && ctx.Message.Text == "ping" })
	return &seen
}

// Live tracking keeps the pts the next difference starts from, so it is
// written back to storage as it advances, but off the receive goroutine.
func TestUpdateRecoveryFlushWritesTrackedState(t *testing.T) {
	st := &recordingUpdateStateStore{MemoryStorage: NewMemoryStorage()}
	c, _ := newStoredClient(t, st)
	r := c.updateRec
	seedEngine(r, 10, 0, 100, 1)

	r.trackPTS(11, 1)
	r.trackQTS(1)
	r.trackSeq(2, 101)
	r.applyState(102, 3) // a short message's date, or a difference caught up
	r.trackChannelPTS(100, 5, 1)
	r.trackChannelPTS(100, 6, 1)
	r.trackChannelPTS(200, 9, 1)
	if got := st.writes(); got != 0 {
		t.Fatalf("live tracking reached storage %d time(s); want 0", got)
	}

	r.flushTracked()
	// One write for the account state, one for each channel.
	if got := st.writes(); got != 3 {
		t.Fatalf("flush made %d writes; want 3", got)
	}
	state, err := st.LoadUpdateState("s")
	if err != nil || state == nil {
		t.Fatalf("load update state: %v, %v", state, err)
	}
	if state.Pts != 11 || state.Qts != 1 || state.Date != 102 || state.Seq != 3 {
		t.Errorf("stored state = %+v; want pts 11, qts 1, date 102, seq 3", *state)
	}
	for channelID, want := range map[int64]int32{100: 6, 200: 9} {
		if got := channelPTSIn(t, st, channelID); got != want {
			t.Errorf("stored pts of channel %d = %d; want %d", channelID, got, want)
		}
	}

	// Everything queued was written: a second flush has nothing left.
	r.flushTracked()
	if got := st.writes(); got != 3 {
		t.Fatalf("second flush made %d writes in total; want 3", got)
	}
}

// A recovery pass writes a channel's pts at once, which covers what live
// tracking had queued for it.
func TestUpdateRecoveryPassWriteCoversQueuedChannel(t *testing.T) {
	st := &recordingUpdateStateStore{MemoryStorage: NewMemoryStorage()}
	c, _ := newStoredClient(t, st)
	r := c.updateRec
	seedEngine(r, 10, 0, 100, 1)

	r.trackChannelPTS(100, 5, 1)
	r.setChannelPTS(100, 9)
	if got := st.writes(); got != 1 {
		t.Fatalf("setChannelPTS made %d writes; want 1", got)
	}

	r.flushTracked()
	if got := st.writes(); got != 1 {
		t.Fatalf("flush wrote the channel again: %d writes; want 1", got)
	}
}

// A channel dropped from tracking has nothing left to write back.
func TestUpdateRecoveryDroppedChannelIsNotWrittenBack(t *testing.T) {
	st := &recordingUpdateStateStore{MemoryStorage: NewMemoryStorage()}
	c, _ := newStoredClient(t, st)
	r := c.updateRec
	seedEngine(r, 10, 0, 100, 1)

	r.trackChannelPTS(100, 5, 1)
	r.dropChannel(100)
	if got := st.writes(); got != 1 {
		t.Fatalf("dropChannel made %d writes; want 1", got)
	}

	r.flushTracked()
	if got := channelPTSIn(t, st, 100); got != 0 {
		t.Fatalf("dropped channel written back with pts %d; want 0", got)
	}
}

// The recovery loop writes what live tracking queues, after its flush delay.
// The server state the engine was seeded with is queued the same way.
func TestUpdateRecoveryLoopWritesTrackedState(t *testing.T) {
	st := &recordingUpdateStateStore{MemoryStorage: NewMemoryStorage()}
	c, _ := newStoredClient(t, st)
	c.updateRec.flushDelay = 10 * time.Millisecond
	c.updateRec.seedFromServer(&tg.UpdatesState{PTS: 1, Date: 1, Seq: 1})
	c.updateRec.start()
	t.Cleanup(c.stopUpdateRecovery)
	accountPts := func() int32 {
		state, err := st.LoadUpdateState("s")
		if err != nil || state == nil {
			return 0
		}
		return state.Pts
	}
	waitForCond(t, "the seeded state to reach storage", 2*time.Second,
		func() bool { return accountPts() == 1 })

	pushChannelMessage(c, 4000, 4000, "first")
	waitForCond(t, "the first tracked pts to reach storage", 2*time.Second,
		func() bool { return channelPTSIn(t, st, 10) == 4000 })

	pushChannelMessage(c, 4001, 4001, "second")
	pushChannelMessage(c, 4002, 4002, "third")
	waitForCond(t, "the advanced pts to reach storage", 2*time.Second,
		func() bool { return channelPTSIn(t, st, 10) == 4002 })
}

// Storage lags live tracking by at most one flush. Loading it again, as
// postConnect does after a DC migration, must not pull tracked values back.
func TestUpdateRecoveryLoadPersistedDoesNotRewindTrackedState(t *testing.T) {
	st := &recordingUpdateStateStore{MemoryStorage: NewMemoryStorage()}
	c, _ := newStoredClient(t, st)
	r := c.updateRec

	r.seedFromServer(&tg.UpdatesState{PTS: 10, Date: 100, Seq: 1})
	r.trackChannelPTS(100, 5, 1)
	r.flushTracked()
	r.loadPersisted() // the first load is the one that counts

	// Advanced since the last flush: storage still holds the older values.
	r.trackPTS(11, 1)
	r.trackChannelPTS(100, 6, 1)
	r.loadPersisted()

	if got := engineState(r).Pts; got != 11 {
		t.Fatalf("pts = %d after loading storage again; want 11, the tracked one", got)
	}
	if got := r.channelPTS(100); got != 6 {
		t.Fatalf("channel pts = %d after loading storage again; want 6, the tracked one", got)
	}
}

// shutdown is the last write: a restart goes through Disconnect.
func TestUpdateRecoveryShutdownWritesTrackedState(t *testing.T) {
	st := &recordingUpdateStateStore{MemoryStorage: NewMemoryStorage()}
	c, _ := newStoredClient(t, st)
	r := c.updateRec
	seedEngine(r, 10, 0, 100, 1)
	r.trackPTS(11, 1)
	r.trackChannelPTS(100, 5, 1)

	c.stopUpdateRecovery()
	state, err := st.LoadUpdateState("s")
	if err != nil || state == nil || state.Pts != 11 {
		t.Fatalf("stored state = %+v, %v; want pts 11", state, err)
	}
	if got := channelPTSIn(t, st, 100); got != 5 {
		t.Fatalf("stored pts of channel 100 = %d; want 5", got)
	}
}

// Storage without an update state store can take no write: nothing may be
// written to it, and nothing stays owed either.
func TestUpdateRecoveryFlushWithoutStoreOwesNothing(t *testing.T) {
	c, _ := newClientWithBotRPCMock(t)
	if c.UpdateState() != nil {
		t.Fatal("a client without storage has an update state store")
	}
	r := c.updateRec
	seedEngine(r, 10, 0, 100, 1)
	r.trackPTS(11, 1)
	r.trackChannelPTS(100, 5, 1)

	r.flushTracked()
	c.stopUpdateRecovery()

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.dirtyState || len(r.dirtyChannels) != 0 {
		t.Fatalf("state stays owed without a store: dirtyState = %v, %d dirty channel(s)",
			r.dirtyState, len(r.dirtyChannels))
	}
}

// After a restart the account difference starts from the pts the previous
// process tracked, not from the one its last recovery pass left.
func TestUpdateRecoveryRestartDifferenceStartsAtTrackedPts(t *testing.T) {
	st := &recordingUpdateStateStore{MemoryStorage: NewMemoryStorage()}

	prev, _ := newStoredClient(t, st)
	prev.updateRec.seedFromServer(&tg.UpdatesState{PTS: 10, Date: 100, Seq: 1})
	for pts := int32(11); pts <= 12; pts++ {
		prev.processRawUpdate(&tg.Updates{
			Updates: []tg.UpdateClass{&tg.UpdateNewMessage{
				Message: &tg.Message{
					ID:     pts,
					PeerID: &tg.PeerUser{UserID: 5},
					FromID: &tg.PeerUser{UserID: 5},
				},
				PTS:      pts,
				PTSCount: 1,
			}},
			Seq:  pts,
			Date: 100 + pts,
		})
	}
	prev.stopUpdateRecovery()

	// postConnect's order: the persisted state is loaded first, and the
	// server's current state only fills in when nothing was persisted.
	c, mock := newStoredClient(t, st)
	c.updateRec.loadPersisted()
	c.updateRec.seedFromServer(&tg.UpdatesState{PTS: 1, Date: 1, Seq: 1})
	mock.setResult(tg.UpdatesGetDifferenceTypeID, &tg.UpdatesDifferenceEmpty{Date: 1, Seq: 1})
	c.updateRec.pass()

	var asked int32
	mock.mu.Lock()
	for _, req := range mock.calls {
		if r, ok := req.(*tg.UpdatesGetDifferenceRequest); ok {
			asked = r.PTS
		}
	}
	mock.mu.Unlock()
	if asked != 12 {
		t.Fatalf("getDifference asked from pts %d after a restart; want 12, the last pts tracked", asked)
	}
}

// Where the previous process stopped, the next message is contiguous: no gap,
// so no channel difference is fetched for it.
func TestUpdateRecoveryRestartSeesNoGapAtTrackedPts(t *testing.T) {
	st := &recordingUpdateStateStore{MemoryStorage: NewMemoryStorage()}
	const ch = int64(10)

	prev, _ := newStoredClient(t, st)
	prev.updateRec.trackChannelPTS(ch, 4000, 1)
	prev.updateRec.setChannelPTS(ch, 4001) // what a recovery pass leaves behind
	prev.updateRec.trackChannelPTS(ch, 4002, 1)
	prev.updateRec.trackChannelPTS(ch, 4003, 1)
	prev.stopUpdateRecovery()

	c, _ := newStoredClient(t, st)
	c.updateRec.seedFromServer(&tg.UpdatesState{PTS: 1, Date: 1, Seq: 1})
	c.updateRec.loadPersisted()
	pushChannelMessage(c, 4004, 4004, "next")

	c.updateRec.mu.Lock()
	pending := len(c.updateRec.pending)
	c.updateRec.mu.Unlock()
	if pending != 0 {
		t.Fatalf("the first message after a restart opened a gap in %d channel(s); want 0", pending)
	}
}

// The other order of the race in TestRecoveryRedeliversTheMessageThatOpenedTheGap:
// the difference delivers a message, and its push arrives afterwards.
func TestUpdateRecoveryPushAfterDifferenceIsNotRedispatched(t *testing.T) {
	c, mock := newClientWithBotRPCMock(t)
	const ch = int64(10)
	c.CachePeer(ch, &tg.InputPeerChannel{ChannelID: ch, AccessHash: 7})
	seen := countPings(c)

	c.updateRec.seedFromServer(&tg.UpdatesState{PTS: 1, Date: 1, Seq: 1})
	mock.setResult(tg.UpdatesGetDifferenceTypeID, &tg.UpdatesDifferenceEmpty{Date: 1, Seq: 1})
	mock.setResult(tg.UpdatesGetChannelDifferenceTypeID, &tg.UpdatesChannelDifference{
		NewMessages: []tg.MessageClass{&tg.Message{
			ID:      200,
			Message: "ping",
			PeerID:  &tg.PeerChannel{ChannelID: ch},
			FromID:  &tg.PeerUser{UserID: 3},
		}},
		PTS:   5000,
		Final: true,
	})
	c.updateRec.mu.Lock()
	c.updateRec.pending[ch] = true
	c.updateRec.mu.Unlock()
	c.updateRec.pass()

	pushChannelMessage(c, 200, 5000, "ping")
	if got := seen.Load(); got != 1 {
		t.Fatalf("one message was dispatched %d times; want 1", got)
	}
}

// The account-level difference wraps its messages the same way.
func TestUpdateRecoveryAccountDifferenceDoesNotRedeliverPushedMessage(t *testing.T) {
	c, mock := newClientWithBotRPCMock(t)
	seen := countPings(c)
	c.updateRec.seedFromServer(&tg.UpdatesState{PTS: 10, Date: 100, Seq: 1})

	// One pts event the client is not told about sits before the message.
	c.processRawUpdate(&tg.Updates{
		Updates: []tg.UpdateClass{&tg.UpdateNewMessage{
			Message: &tg.Message{
				ID:      7,
				Message: "ping",
				PeerID:  &tg.PeerUser{UserID: 55},
				FromID:  &tg.PeerUser{UserID: 55},
			},
			PTS:      12,
			PTSCount: 1,
		}},
		Seq:  2,
		Date: 101,
	})
	mock.setResult(tg.UpdatesGetDifferenceTypeID, &tg.UpdatesDifference{
		NewMessages: []tg.MessageClass{&tg.Message{
			ID:      7,
			Message: "ping",
			PeerID:  &tg.PeerUser{UserID: 55},
			FromID:  &tg.PeerUser{UserID: 55},
		}},
		State: &tg.UpdatesState{PTS: 12, Date: 101, Seq: 2},
	})
	c.updateRec.pass()

	if got := seen.Load(); got != 1 {
		t.Fatalf("one message was dispatched %d times; want 1", got)
	}
}

// updates.channelDifferenceTooLong hands back the same bare messages.
func TestUpdateRecoveryTooLongDifferenceDoesNotRedeliverPushedMessage(t *testing.T) {
	c, mock := newClientWithBotRPCMock(t)
	const ch = int64(10)
	c.CachePeer(ch, &tg.InputPeerChannel{ChannelID: ch, AccessHash: 7})
	seen := countPings(c)
	c.updateRec.seedFromServer(&tg.UpdatesState{PTS: 1, Date: 1, Seq: 1})

	pushChannelMessage(c, 100, 10, "hi")
	pushChannelMessage(c, 200, 20, "ping")
	mock.setResult(tg.UpdatesGetDifferenceTypeID, &tg.UpdatesDifferenceEmpty{Date: 1, Seq: 1})
	mock.setResult(tg.UpdatesGetChannelDifferenceTypeID, &tg.UpdatesChannelDifferenceTooLong{
		Timeout: 6000,
		Messages: []tg.MessageClass{&tg.Message{
			ID:      200,
			Message: "ping",
			PeerID:  &tg.PeerChannel{ChannelID: ch},
			FromID:  &tg.PeerUser{UserID: 3},
		}},
	})
	c.updateRec.pass()

	if got := seen.Load(); got != 1 {
		t.Fatalf("one message was dispatched %d times; want 1", got)
	}
	if got := c.updateRec.channelPTS(ch); got != 6000 {
		t.Fatalf("channel pts = %d, want 6000 after tooLong", got)
	}
}

// Only a message's arrival is told apart by identity: two edits of one
// message are two events, and both are dispatched.
func TestHandleUpdatesEditsOfOneMessageAreBothDispatched(t *testing.T) {
	c, _ := newClientWithBotRPCMock(t)
	var seen atomic.Int32
	c.OnEditedMessage(func(ctx *Context, m *types.Message) { seen.Add(1) },
		func(ctx *Context) bool { return ctx.EditedMessage != nil })
	msg := &tg.Message{ID: 200, Message: "v", PeerID: &tg.PeerChannel{ChannelID: 10}}

	c.processRawUpdate(&tg.Updates{Updates: []tg.UpdateClass{
		&tg.UpdateEditChannelMessage{Message: msg, PTS: 5001, PTSCount: 1},
		&tg.UpdateEditChannelMessage{Message: msg, PTS: 5002, PTSCount: 1},
	}})
	if got := seen.Load(); got != 2 {
		t.Fatalf("two edits were dispatched %d time(s); want 2", got)
	}
}
