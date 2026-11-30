package session

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/mtgo-labs/mtgo/tg"
)

// A handler that blocks must not stall the receive loop: updates queue up
// (and eventually drop) while responses keep arriving. dispatchUpdate used to
// acquire its semaphore in the caller, so a handler stuck in an RPC parked
// whoever dispatched the next update — the receive loop itself.
func TestWedgedUpdateHandlerDoesNotStallTheReceiveLoop(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)
	release := make(chan struct{})
	s.SetUpdateHandler(func(tg.TLObject) { <-release })
	cleanup := startTestWorkers(s, mt)
	defer func() {
		close(release) // let the wedged handlers finish before goleak checks
		cleanup()
	}()

	for i := 0; i < 200; i++ { // more than updateSem holds
		s.dispatchUpdate(&tg.UpdateConfig{})
	}

	msgID, done := sendPending(t, s, mt)
	mt.recvCh <- makeEncryptedResponse(s, makeServerMsgID(), 0, &tg.Pong{MsgID: msgID, PingID: 1})
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("RPC failed while update handlers were wedged: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the receive loop stalled behind wedged update handlers")
	}
}

// Past the queue's capacity an update is dropped and counted, never held
// back: every update sent must show up either delivered or dropped.
func TestUpdateQueueOverflowIsCountedNotLost(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)
	release := make(chan struct{})
	var delivered atomic.Int64
	s.SetUpdateHandler(func(tg.TLObject) {
		<-release
		delivered.Add(1)
	})
	cleanup := startTestWorkers(s, mt)
	defer cleanup()

	const sent = 3 * updateQueueCapacity
	for i := 0; i < sent; i++ {
		s.dispatchUpdate(&tg.UpdateConfig{})
	}
	if s.DroppedUpdates() == 0 {
		t.Fatal("nothing was dropped even though every handler was wedged and the queue was full")
	}

	close(release)
	deadline := time.Now().Add(5 * time.Second)
	for delivered.Load()+int64(s.DroppedUpdates()) < sent {
		if time.Now().After(deadline) {
			t.Fatalf("delivered %d + dropped %d = %d, want %d", delivered.Load(), s.DroppedUpdates(), delivered.Load()+int64(s.DroppedUpdates()), sent)
		}
		time.Sleep(time.Millisecond)
	}
}
