package session

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mtgo-labs/mtgo/tg"
)

// runReadLoop starts a read loop over mt, the way startTestWorkers does, and
// returns the channel that receives how it ended.
func runReadLoop(t *testing.T, s *Session, mt *mockTransport) chan error {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	s.ackCh = make(chan int64, 1024)
	s.pingCbs = make(map[int64]chan struct{})
	s.done = make(chan struct{})
	s.sm.forceSetState(StateActive)
	go func() { _ = s.ackLoop(ctx) }()
	errCh := make(chan error, 1)
	go func() { errCh <- s.readLoop(ctx) }()
	t.Cleanup(func() { cancel(); close(s.done); mt.Close() })
	return errCh
}

func loopAlive(t *testing.T, errCh chan error) bool {
	t.Helper()
	select {
	case err := <-errCh:
		t.Logf("read loop ended: %v", err)
		return false
	default:
		return true
	}
}

// waitForDrops blocks until the session has dropped n frames.
func waitForDrops(t *testing.T, s *Session, n uint64) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for s.DroppedFrames() < n {
		if time.Now().After(deadline) {
			t.Fatalf("dropped %d frames, want %d", s.DroppedFrames(), n)
		}
		time.Sleep(time.Millisecond)
	}
}

// A frame addressed to another auth key means the session's key state and
// the server's have diverged. It ends the session; it used to be dropped
// like any other bad frame, leaving every call to time out.
func TestInboundFrameForAnotherAuthKeyEndsTheSession(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)
	errCh := runReadLoop(t, s, mt)
	msgID, done := sendPending(t, s, mt)

	frame := makeEncryptedResponse(s, makeServerMsgID(), 0, &tg.Pong{MsgID: msgID, PingID: 1})
	frame[0] ^= 0xFF
	mt.recvCh <- frame

	select {
	case err := <-errCh:
		if !errors.Is(err, ErrAuthKeyMismatch) {
			t.Fatalf("read loop ended with %v, want ErrAuthKeyMismatch", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("read loop kept running for a frame addressed to another auth key")
	}
	select {
	case err := <-done:
		if !errors.Is(err, ErrAuthKeyMismatch) {
			t.Errorf("caller released with %v, want ErrAuthKeyMismatch", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the pending call was not released when the session ended")
	}
}

// Any other failed check drops just that frame. The connection stays up, the
// drop is counted, and a short frame cannot crash the loop.
func TestFailedIntegrityCheckDropsTheFrameNotTheConnection(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)
	errCh := runReadLoop(t, s, mt)
	msgID, done := sendPending(t, s, mt)

	tampered := makeEncryptedResponse(s, makeServerMsgID(), 0, &tg.Pong{MsgID: msgID, PingID: 1})
	tampered[len(tampered)-1] ^= 0x01
	mt.recvCh <- tampered
	waitForDrops(t, s, 1)

	// A frame for a session this client never had.
	other := make([]byte, 8)
	other[0] = 0x55
	var body bytes.Buffer
	(&tg.Pong{MsgID: msgID, PingID: 1}).Encode(&body)
	mt.recvCh <- packServerFrameFor(s, other, makeServerMsgID(), 0, body.Bytes())
	waitForDrops(t, s, 2)

	mt.recvCh <- []byte{1, 2, 3, 4, 5} // neither a frame nor a quick-ack token
	waitForDrops(t, s, 3)
	if !loopAlive(t, errCh) {
		t.Fatal("the read loop ended on bad frames")
	}

	// The connection is still good.
	mt.recvCh <- makeEncryptedResponse(s, makeServerMsgID(), 0, &tg.Pong{MsgID: msgID, PingID: 1})
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("a good frame after bad ones: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a good frame after bad ones was not processed")
	}
}

// The server rejects a message whose msg_id time is wrong and states its own
// time in the rejection. That message used to be thrown out by the time check
// it was meant to fix, so a client with a persisted key and a skewed clock
// could never connect.
func TestClockSkewIsCorrectedByServerTimeSync(t *testing.T) {
	for _, tc := range []struct {
		skew time.Duration
		code int32
	}{
		{-5 * time.Minute, 16},  // host behind: msg_id too low
		{+10 * time.Minute, 17}, // host ahead: msg_id too high
	} {
		s := newSessionWithAuthKey(t)
		mt := newMockTransport()
		s.SetTransport(mt)
		s.SetClock(fixedClock{time.Now().Add(tc.skew)})
		go func() {
			data, ok := <-mt.sendCh
			if !ok {
				return
			}
			ping := unpackIncoming(data, s)
			if ping == nil {
				return
			}
			// makeServerMsgID is stamped in real time, which is the server's.
			mt.recvCh <- makeEncryptedResponse(s, makeServerMsgID(), 0, &tg.BadMsgNotification{BadMsgID: ping.MsgID, ErrorCode: tc.code})
			data, ok = <-mt.sendCh // the retry, once the client knows the time
			if !ok {
				return
			}
			if ping = unpackIncoming(data, s); ping != nil {
				var pong bytes.Buffer
				(&tg.Pong{MsgID: ping.MsgID, PingID: 0}).Encode(&pong)
				mt.recvCh <- packServerFrame(s, makeServerMsgID(), 0, pong.Bytes())
			}
		}()
		started := time.Now()
		err := s.Start(3 * time.Second)
		if err != nil {
			t.Errorf("host clock off by %v: Start failed after %v: %v", tc.skew, time.Since(started).Round(time.Millisecond), err)
		} else if elapsed := time.Since(started); elapsed > 2*time.Second {
			t.Errorf("host clock off by %v: Start took %v", tc.skew, elapsed.Round(time.Millisecond))
		}
		s.Stop()
	}
}

// The server may put its time message first inside a container. It has to be
// handled once, and the rest of the container delivered.
func TestServerTimeSyncAsFirstContainerChildDeliversTheRest(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)
	s.SetClock(fixedClock{time.Now().Add(-5 * time.Minute)})
	newSessions := make(chan int64, 4)
	s.SetOnNewSession(func(firstMsgID, uniqueID, serverSalt int64) { newSessions <- uniqueID })
	errCh := runReadLoop(t, s, mt)
	msgID, done := sendPending(t, s, mt)

	firstID, secondID := makeServerMsgID(), makeServerMsgID()
	var container bytes.Buffer
	tg.WriteInt(&container, tg.MsgContainerID)
	tg.WriteInt(&container, 2)
	var created, result bytes.Buffer
	(&tg.NewSessionCreated{FirstMsgID: firstID, UniqueID: 0x5A, ServerSalt: 5}).Encode(&created)
	(&tg.RPCResult{ReqMsgID: msgID, Result: &tg.Pong{MsgID: msgID, PingID: 1}}).Encode(&result)
	writeRawMTProtoMessage(&container, firstID, 0, created.Bytes())
	writeRawMTProtoMessage(&container, secondID, 0, result.Bytes())
	mt.recvCh <- makeEncryptedRawResponse(s, makeServerMsgID(), 0, container.Bytes())

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("the result behind the time message was not delivered: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the result behind the time message was not delivered")
	}
	select {
	case <-newSessions:
	case <-time.After(2 * time.Second):
		t.Fatal("new_session_created was not reported")
	}
	select {
	case extra := <-newSessions:
		t.Fatalf("new_session_created was reported twice (unique_id %d)", extra)
	default:
	}
	if n := s.DroppedFrames(); n != 0 {
		t.Errorf("%d frames dropped on the way to the corrected time", n)
	}
	if !loopAlive(t, errCh) {
		t.Fatal("the read loop ended")
	}
}

// After the session id is rotated, responses to queries sent under the old id
// are still tagged with it. They used to be dropped as "session_id mismatch".
func TestResponseForPreviousSessionIDIsAcceptedAfterRotation(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)
	errCh := runReadLoop(t, s, mt)
	msgID, done := sendPending(t, s, mt)
	if s.previousSessionIDBytes() != nil {
		t.Fatal("a session that never rotated reports a previous id")
	}
	previous := append([]byte(nil), s.sessionIDBytes()...)
	s.resetMessageSession(0, time.Now().Unix())

	var body bytes.Buffer
	(&tg.Pong{MsgID: msgID, PingID: 1}).Encode(&body)
	mt.recvCh <- packServerFrameFor(s, previous, makeServerMsgID(), 0, body.Bytes())
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("response tagged with the previous session id: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("response tagged with the previous session id was not delivered")
	}

	// An id that was never this session's is still refused.
	msgID2, done2 := sendPending(t, s, mt)
	var body2 bytes.Buffer
	(&tg.Pong{MsgID: msgID2, PingID: 1}).Encode(&body2)
	mt.recvCh <- packServerFrameFor(s, []byte{9, 9, 9, 9, 9, 9, 9, 9}, makeServerMsgID(), 0, body2.Bytes())
	waitForDrops(t, s, 1)
	select {
	case err := <-done2:
		t.Fatalf("a frame for a session this client never had resolved a call: %v", err)
	default:
	}
	s.pending.Reject(msgID2, errors.New("cleanup"))
	_ = done2
	if !loopAlive(t, errCh) {
		t.Fatal("the read loop ended")
	}
}
