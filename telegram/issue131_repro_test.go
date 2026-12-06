package telegram

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// Issue #131 repro: update recovery re-dispatched messages the live push had
// already delivered, because a difference page's messages are re-wrapped
// without pts, and asked for a channel's difference from the pts of the last
// recovery pass instead of the last one tracked.

// A supergroup message reaches the handlers twice: once from the live push
// and once from the gap recovery that same push triggers.
func TestRecoveryRedeliversTheMessageThatOpenedTheGap(t *testing.T) {
	c, mock := newClientWithBotRPCMock(t)
	c.state.setConnected(true)

	const ch = int64(10)
	peer := &tg.PeerChannel{ChannelID: ch}
	chats := []tg.ChatClass{&tg.Channel{ID: ch, AccessHash: 7, Title: "g"}}

	var seen atomic.Int32
	c.OnMessage(func(ctx *Context, m *types.Message) { seen.Add(1) },
		func(ctx *Context) bool { return ctx.Message != nil && ctx.Message.Text == "ping" })

	// postConnect seeds recovery from updates.getState.
	c.updateRec.seedFromServer(&tg.UpdatesState{PTS: 1, Date: 1, Seq: 1})

	// An earlier message of the channel: its pts is the tracked one.
	c.processRawUpdate(&tg.Updates{
		Updates: []tg.UpdateClass{&tg.UpdateNewChannelMessage{
			Message:  &tg.Message{ID: 100, Message: "hi", PeerID: peer, FromID: &tg.PeerUser{UserID: 2}},
			PTS:      4998,
			PTSCount: 1,
		}},
		Chats: chats,
	})

	msg := &tg.Message{ID: 200, Message: "ping", PeerID: peer, FromID: &tg.PeerUser{UserID: 3}}

	// The live push. One pts event the bot is never told about (another
	// bot's message, a reaction, ...) sits between the tracked pts and this.
	c.processRawUpdate(&tg.Updates{
		Updates: []tg.UpdateClass{&tg.UpdateNewChannelMessage{Message: msg, PTS: 5000, PTSCount: 1}},
		Chats:   chats,
	})
	t.Logf("after the live push: handler ran %d time(s)", seen.Load())

	// What the server answers a pass that starts at the tracked pts: the
	// difference up to now, which holds the message that opened the gap.
	mock.setResult(tg.UpdatesGetDifferenceTypeID, &tg.UpdatesDifferenceEmpty{Date: 1, Seq: 1})
	mock.setResult(tg.UpdatesGetChannelDifferenceTypeID, &tg.UpdatesChannelDifference{
		NewMessages: []tg.MessageClass{msg},
		PTS:         5000,
		Final:       true,
		Chats:       chats,
	})
	c.updateRec.pass() // what the recovery loop does with a detected gap
	t.Logf("after one recovery pass: handler ran %d time(s)", seen.Load())

	mock.mu.Lock()
	for _, req := range mock.calls {
		t.Logf("recovery asked: %T", req)
	}
	mock.mu.Unlock()

	if got := seen.Load(); got != 1 {
		t.Fatalf("one message was dispatched %d times; want 1", got)
	}
}

// serverDifference answers updates.getChannelDifference the way the server
// does: with the messages that came after the pts the client asked from. In
// the test below each message is one pts event, its ID.
type serverDifference struct {
	*mockBotRPCInvoke
	messages []tg.MessageClass // what the server holds, oldest first
	chats    []tg.ChatClass
}

func (s *serverDifference) RPCInvoke(ctx context.Context, req tg.TLObject, decode func(*tg.Reader) (tg.TLObject, error)) (tg.TLObject, error) {
	s.mu.Lock()
	s.calls = append(s.calls, req)
	s.mu.Unlock()
	r, ok := req.(*tg.UpdatesGetChannelDifferenceRequest)
	if !ok {
		return s.mockBotRPCInvoke.RPCInvoke(ctx, req, decode)
	}
	var (
		newer []tg.MessageClass
		pts   = r.PTS
	)
	for _, msg := range s.messages {
		if m, ok := msg.(*tg.Message); ok && m.ID > r.PTS {
			newer = append(newer, m)
			pts = m.ID
		}
	}
	if len(newer) == 0 {
		return &tg.UpdatesChannelDifferenceEmpty{PTS: r.PTS, Final: true}, nil
	}
	return &tg.UpdatesChannelDifference{NewMessages: newer, PTS: pts, Final: true, Chats: s.chats}, nil
}

// A channel's pts is written to storage only by a recovery pass, never by
// live tracking. After a restart the new process asks for the difference
// from that stale pts, and so fetches messages the previous process
// already handled.
func TestRecoveryAsksFromAStalePtsAfterRestart(t *testing.T) {
	st := NewMemoryStorage()
	const ch = int64(10)
	peer := &tg.PeerChannel{ChannelID: ch}
	chats := []tg.ChatClass{&tg.Channel{ID: ch, AccessHash: 7, Title: "g"}}

	// One process over the session's storage, as postConnect sets it up.
	process := func() (*Client, *serverDifference) {
		c, _ := NewClient(1, "test", &Config{SessionName: "s"})
		c.state.setConnected(true)
		c.mu.Lock()
		c.storage = st
		c.mu.Unlock()
		mock := &serverDifference{mockBotRPCInvoke: newMockBotRPCInvoke(), chats: chats}
		mock.setResult(tg.UpdatesGetDifferenceTypeID, &tg.UpdatesDifferenceEmpty{Date: 1, Seq: 1})
		c.testInvoker = mock
		return c, mock
	}
	push := func(c *Client, text string, pts int32) {
		c.processRawUpdate(&tg.Updates{
			Updates: []tg.UpdateClass{&tg.UpdateNewChannelMessage{
				Message:  &tg.Message{ID: pts, Message: text, PeerID: peer, FromID: &tg.PeerUser{UserID: 3}},
				PTS:      pts,
				PTSCount: 1,
			}},
			Chats: chats,
		})
	}
	old := func(id int32, text string) *tg.Message {
		return &tg.Message{ID: id, Message: text, PeerID: peer, FromID: &tg.PeerUser{UserID: 3}}
	}

	// The previous process: a message, a recovery pass (the only writer of a
	// channel's persisted pts), and two more messages it handled after it.
	prev, mock := process()
	prev.updateRec.seedFromServer(&tg.UpdatesState{PTS: 1, Date: 1, Seq: 1})
	push(prev, "old 1", 4000)
	// 4001 is an event the bot is never pushed; the pass fetches it.
	mock.messages = []tg.MessageClass{old(4000, "old 1"), old(4001, "other bot")}
	prev.updateRec.mu.Lock()
	prev.updateRec.pending[ch] = true // as a detected gap queues it
	prev.updateRec.mu.Unlock()
	prev.updateRec.pass()
	push(prev, "old 2", 4002)
	push(prev, "old 3", 4003)
	// A restart stops the previous process first; Disconnect ends with this
	// write of what its live tracking last advanced.
	prev.stopUpdateRecovery()

	// The restart: a new process over the same storage.
	c, mock := process()
	var again atomic.Int32
	c.OnMessage(func(ctx *Context, m *types.Message) { again.Add(1) },
		func(ctx *Context) bool {
			return ctx.Message != nil && ctx.Message.Text != "" && ctx.Message.Text[0] == 'o'
		})
	c.updateRec.loadPersisted()
	c.updateRec.seedFromServer(&tg.UpdatesState{PTS: 1, Date: 1, Seq: 1})

	push(c, "new", 5000)
	mock.messages = []tg.MessageClass{
		old(4000, "old 1"), old(4001, "other bot"),
		old(4002, "old 2"), old(4003, "old 3"),
		old(5000, "new"),
	}
	c.updateRec.pass()

	mock.mu.Lock()
	var asked int32
	for _, req := range mock.calls {
		if r, ok := req.(*tg.UpdatesGetChannelDifferenceRequest); ok {
			asked = r.PTS
		}
	}
	mock.mu.Unlock()
	t.Logf("the previous process tracked pts 4003; after the restart recovery asked from pts %d", asked)
	t.Logf("messages the previous process had handled, dispatched again: %d", again.Load())

	if asked != 4003 {
		t.Fatalf("getChannelDifference asked from pts %d after a restart; want 4003, the last pts the previous process tracked", asked)
	}
	if got := again.Load(); got != 0 {
		t.Fatalf("messages the previous process had handled were dispatched %d time(s) after the restart; want 0", got)
	}
}
