package session

import (
	"encoding/binary"
	"errors"
	"testing"
	"time"

	"github.com/mtgo-labs/mtgo/tg"
)

// registerAged registers a pending call and backdates its send time, so the
// state check treats it as age old.
func registerAged(t testing.TB, s *Session, msgID int64, age time.Duration) *CallHandle {
	t.Helper()
	h, err := s.pending.Register(msgID, false)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	h.mu.Lock()
	h.sentAt = time.Now().Add(-age).UnixNano()
	h.mu.Unlock()
	return h
}

// readSentFrame returns the next frame the client wrote, or fails after a
// short wait.
func readSentFrame(t testing.TB, s *Session, mt *mockTransport) *tg.MTProtoMessageRaw {
	t.Helper()
	select {
	case frame := <-mt.sendCh:
		raw, err := unpackClientRaw(s, frame)
		if err != nil {
			t.Fatalf("unpack client frame: %v", err)
		}
		return raw
	case <-time.After(2 * time.Second):
		t.Fatal("the client wrote nothing")
		return nil
	}
}

func TestStateCheckLoopAsksAboutOverdueQueries(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)
	cleanup := startTestWorkers(s, mt)
	defer cleanup()
	// The full lifecycle creates the state-request table before the check
	// loop starts; startTestWorkers bypasses that.
	s.stateReqs = make(map[int64]*pendingStateReq)

	overdueID := s.msgFactory.AllocateMsgID()
	overdue := registerAged(t, s, overdueID, 2*time.Second)
	freshID := s.msgFactory.AllocateMsgID()
	registerAged(t, s, freshID, time.Millisecond)
	ackedID := s.msgFactory.AllocateMsgID()
	registerAged(t, s, ackedID, 2*time.Second).acked.Store(true)

	s.checkPendingStates()

	// The request names exactly the overdue, unacknowledged query.
	req := readSentFrame(t, s, mt)
	if len(req.BodyRaw) < 4 || binary.LittleEndian.Uint32(req.BodyRaw[:4]) != tg.MsgsStateReqTypeID {
		t.Fatalf("client sent %x, want msgs_state_req", req.BodyRaw)
	}
	r := tg.NewReader(req.BodyRaw[4:])
	ids, err := r.ReadVectorLong()
	tg.ReleaseReader(r)
	if err != nil {
		t.Fatalf("read msgs_state_req msg_ids: %v", err)
	}
	if len(ids) != 1 || ids[0] != overdueID {
		t.Fatalf("msgs_state_req asks about %v, want exactly the overdue query %d", ids, overdueID)
	}
	s.stateReqMu.Lock()
	_, tracked := s.stateReqs[req.MsgID]
	s.stateReqMu.Unlock()
	if !tracked {
		t.Fatalf("state request %d is not tracked for its answer", req.MsgID)
	}

	// The server answers: the query never arrived. The caller must be released
	// to retry instead of waiting for its own timeout.
	mt.recvCh <- makeEncryptedResponse(s, makeServerMsgID(), 0, &tg.MsgsStateInfo{ReqMsgID: req.MsgID, Info: "\x02"})
	select {
	case <-overdue.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("the query the server never received is still pending")
	}
	if _, _, err := overdue.Result(); !errors.Is(err, ErrMsgNotReceived) {
		t.Errorf("caller released with %v, want ErrMsgNotReceived", err)
	}
	s.stateReqMu.Lock()
	_, tracked = s.stateReqs[req.MsgID]
	s.stateReqMu.Unlock()
	if tracked {
		t.Error("an answered state request is still tracked")
	}
	if !s.pending.Has(freshID) || !s.pending.Has(ackedID) {
		t.Error("the state check disturbed a fresh or an acknowledged query")
	}
}

func TestStateCheckLoopAsksAboutNothingWhenIdle(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)
	cleanup := startTestWorkers(s, mt)
	defer cleanup()

	freshID := s.msgFactory.AllocateMsgID()
	registerAged(t, s, freshID, time.Millisecond)
	ackedID := s.msgFactory.AllocateMsgID()
	registerAged(t, s, ackedID, 2*time.Second).acked.Store(true)

	s.checkPendingStates()

	select {
	case frame := <-mt.sendCh:
		t.Fatalf("client wrote %d bytes, want no traffic", len(frame))
	case <-time.After(100 * time.Millisecond):
	}
	if n := len(s.stateReqs); n != 0 {
		t.Errorf("%d state requests tracked, want none", n)
	}
}

func TestSendStateReqStopsWhenSessionIsClosing(t *testing.T) {
	s := newSessionWithAuthKey(t)
	s.SetTransport(newMockTransport())
	s.done = make(chan struct{})
	close(s.done)

	if msgID := s.sendStateReq([]int64{1, 2, 3}); msgID != 0 {
		t.Errorf("sendStateReq sent msg_id %d on a closing session, want 0", msgID)
	}
}

func TestHandleRawMsgsStateInfoIgnoresMalformedBody(t *testing.T) {
	s := newSessionWithAuthKey(t)
	bodies := [][]byte{
		{1, 2, 3},                // shorter than req_msg_id
		{1, 0, 0, 0, 0, 0, 0, 0}, // missing info string
		{1, 0, 0, 0, 0, 0, 0, 0, 9, 'a', 0, 0, 0}, // truncated info string
	}
	for _, body := range bodies {
		s.handleRawMsgsStateInfo(body)
	}
	if n := len(s.stateReqs); n != 0 {
		t.Errorf("%d state requests tracked after malformed answers, want none", n)
	}
}
