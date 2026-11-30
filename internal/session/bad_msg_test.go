package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"testing"
	"time"

	"github.com/mtgo-labs/mtgo/tg"
)

// sendPending sends one query and returns a channel that receives how its
// caller was released.
func sendPending(t *testing.T, s *Session, mt *mockTransport) (int64, chan error) {
	t.Helper()
	msgID := s.msgFactory.AllocateMsgID()
	done := make(chan error, 1)
	go func() {
		_, err := s.Send(context.Background(), msgID, uint32(s.msgFactory.AllocateSeqNo(true)), &tg.PingRequest{PingID: 1}, 30*time.Second)
		done <- err
	}()
	select {
	case <-mt.sendCh:
	case <-time.After(2 * time.Second):
		t.Fatal("the query was not sent")
	}
	return msgID, done
}

// A rejected container is discarded whole. Its children are pending under
// their own ids, so the rejection has to reach each of them; left alone they
// waited out their full per-attempt timeout. Because the server ran none of
// them, the error says "not received", which Invoke retries.
func TestRejectedContainerFailsItsChildrenPromptly(t *testing.T) {
	const containerID int64 = 0x7000000000000001
	rejections := []struct {
		name string
		body tg.TLObject
	}{
		{"bad_msg code 32", &tg.BadMsgNotification{BadMsgID: containerID, ErrorCode: 32}},
		{"bad_msg code 64", &tg.BadMsgNotification{BadMsgID: containerID, ErrorCode: 64}},
		{"bad_server_salt", &tg.BadServerSalt{BadMsgID: containerID, ErrorCode: 48, NewServerSalt: 99}},
	}
	for _, r := range rejections {
		t.Run(r.name, func(t *testing.T) {
			s := newSessionWithAuthKey(t)
			mt := newMockTransport()
			s.SetTransport(mt)
			cleanup := startTestWorkers(s, mt)
			defer cleanup()
			childID, childDone := sendPending(t, s, mt)
			s.containerTracker.TrackContainer(containerID, []int64{childID})

			mt.recvCh <- makeEncryptedResponse(s, makeServerMsgID(), 0, r.body)

			select {
			case err := <-childDone:
				if !errors.Is(err, ErrMsgNotReceived) {
					t.Errorf("child released with %v, want ErrMsgNotReceived so that it is re-sent", err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("the child of a rejected container is still pending")
			}
		})
	}
}

// Code 20 means the server cannot tell whether it received the message, so a
// retry could repeat it. The caller must learn that at once; it used to wait
// for its whole timeout.
func TestBadMsgCode20ReportsUnknownDeliveryAtOnce(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)
	cleanup := startTestWorkers(s, mt)
	defer cleanup()

	loneID, loneDone := sendPending(t, s, mt)
	const containerID int64 = 0x7000000000000002
	childID, childDone := sendPending(t, s, mt)
	s.containerTracker.TrackContainer(containerID, []int64{childID})
	for _, rejected := range []int64{loneID, containerID} {
		mt.recvCh <- makeEncryptedResponse(s, makeServerMsgID(), 0, &tg.BadMsgNotification{BadMsgID: rejected, ErrorCode: 20})
	}

	for name, done := range map[string]chan error{"a lone query": loneDone, "a container child": childDone} {
		select {
		case err := <-done:
			var deliveryErr *DeliveryError
			if !errors.As(err, &deliveryErr) || deliveryErr.State != DeliveryUnknown {
				t.Errorf("%s released with %v, want a DeliveryError with state unknown", name, err)
			}
		case <-time.After(2 * time.Second):
			t.Errorf("%s rejected with code 20 is still pending", name)
		}
	}
}

// With pings disabled an idle connection is not probed: the owner learns of
// its death on the next RPC. The read deadline used to floor at 30 seconds
// regardless, which tore down every quiet session.
func TestIdleReadDeadlineIsOffWhenPingsAreDisabled(t *testing.T) {
	s := newSessionWithAuthKey(t)
	s.SetPingInterval(0)
	if d := s.adaptiveReadTimeout(); d != 0 {
		t.Errorf("read deadline with pings disabled = %v, want none", d)
	}
	s.SetPingInterval(-time.Second)
	if d := s.adaptiveReadTimeout(); d != 0 {
		t.Errorf("read deadline with a negative ping interval = %v, want none", d)
	}
	s.SetPingInterval(time.Minute)
	if d := s.adaptiveReadTimeout(); d != 2*time.Minute {
		t.Errorf("idle read deadline = %v, want twice the ping interval", d)
	}
}

type recvFailsTransport struct {
	mockTransport
	err error
}

func (t *recvFailsTransport) Recv() ([]byte, error) { return nil, t.err }

// A transport that dies during startup must fail Connect at once and say
// why. The reader used to swallow the error until the session was Active, so
// only the startup ping's own timer could end the attempt.
func TestStartFailsFastWhenTransportDiesDuringConnecting(t *testing.T) {
	for _, transportErr := range []error{errors.New("connection reset by peer"), io.EOF} {
		s := newSessionWithAuthKey(t)
		mt := &recvFailsTransport{mockTransport: *newMockTransport(), err: transportErr}
		s.SetTransport(mt)
		started := time.Now()
		err := s.Start(5 * time.Second)
		if err == nil {
			t.Fatalf("Start succeeded although the transport returned %v", transportErr)
		}
		if !errors.Is(err, transportErr) {
			t.Errorf("Start error = %v, want it to carry %v", err, transportErr)
		}
		if elapsed := time.Since(started); elapsed > 2*time.Second {
			t.Errorf("Start took %v to report a dead transport", elapsed)
		}
		s.Stop()
	}
}

type stubTimeoutError struct{}

func (stubTimeoutError) Error() string { return "i/o timeout" }
func (stubTimeoutError) Timeout() bool { return true }

// A transport timeout reaches ClassifyError wrapped; a type assertion only
// saw the bare case and filed the rest as unknown.
func TestClassifyErrorSeesTimeoutsThroughWrapping(t *testing.T) {
	cases := map[string]error{
		"bare":                   stubTimeoutError{},
		"wrapped with %w":        fmt.Errorf("session: send: %w", stubTimeoutError{}),
		"inside a DeliveryError": &DeliveryError{State: DeliveryUnknown, Err: stubTimeoutError{}},
		"a real net timeout":     &net.OpError{Op: "read", Net: "tcp", Err: os.ErrDeadlineExceeded},
	}
	for name, err := range cases {
		if got := ClassifyError(err); got != ClassTransient {
			t.Errorf("%s: classified as %v, want transient", name, got)
		}
	}
	for name, err := range map[string]error{
		"closed":        ErrSessionClosed,
		"not a timeout": io.EOF,
		"other":         errors.New("connection refused"),
	} {
		if got := ClassifyError(err); got == ClassTransient {
			t.Errorf("%s: classified as transient", name)
		}
	}
}
