package session

import (
	"bytes"
	"encoding/binary"
	"sync"
	"testing"
	"time"
)

// fakeClock is a settable Clock: it reports base plus however much real time
// has elapsed since it was set.
type fakeClock struct {
	mu   sync.Mutex
	base time.Time
}

func (f *fakeClock) Now() time.Time {
	f.mu.Lock()
	base := f.base
	f.mu.Unlock()
	return base
}

func (f *fakeClock) set(t time.Time) {
	f.mu.Lock()
	f.base = t
	f.mu.Unlock()
}

func clockSeconds(t *testing.T, got int64) int64 {
	t.Helper()
	return got >> 32
}

// Message IDs are derived from the injected clock, and the server-time offset
// stays relative to it, so a corrected host clock never leaks into the
// timestamps Telegram validates.
func TestMsgIDGeneratorUsesInjectedClock(t *testing.T) {
	clk := &fakeClock{}
	epoch := time.Unix(1_700_000_000, 0)
	clk.set(epoch)

	// Seeded on the system clock, as NewSession does, then handed the
	// injected clock before any offset was learned: IDs follow the clock.
	g := NewMsgIDGenerator(time.Now())
	g.SetClock(clk)
	if got := clockSeconds(t, g.Next()); got != epoch.Unix() {
		t.Fatalf("first msg_id seconds = %d, want %d", got, epoch.Unix())
	}

	// The clock moves and every allocation follows it.
	clk.set(epoch.Add(3 * time.Second))
	if got := clockSeconds(t, g.Next()); got != epoch.Unix()+3 {
		t.Fatalf("msg_id seconds after the clock advanced = %d, want %d", got, epoch.Unix()+3)
	}

	// The offset is measured against the injected clock: telling the
	// generator the server is 10s ahead yields IDs 10s ahead of the clock.
	g.UpdateServerTime(epoch.Add(13 * time.Second))
	if got := clockSeconds(t, g.Next()); got != epoch.Unix()+13 {
		t.Fatalf("msg_id seconds after UpdateServerTime = %d, want %d", got, epoch.Unix()+13)
	}
	clk.set(epoch.Add(4 * time.Second))
	if got := clockSeconds(t, g.Next()); got != epoch.Unix()+14 {
		t.Fatalf("msg_id seconds after the clock advanced again = %d, want %d", got, epoch.Unix()+14)
	}

	// Passive advancement is relative to the injected clock as well.
	clk.set(epoch)
	g2 := NewMsgIDGenerator(time.Now())
	g2.SetClock(clk)
	clk.set(epoch.Add(2 * time.Second))
	g2.AdvanceOffset(epoch.Add(30 * time.Second))
	if got := clockSeconds(t, g2.Next()); got != epoch.Unix()+30 {
		t.Fatalf("msg_id seconds after AdvanceOffset = %d, want %d", got, epoch.Unix()+30)
	}
}

func TestMsgIDGeneratorDefaultClockIsSystemClock(t *testing.T) {
	g := NewMsgIDGenerator(time.Now())
	before := time.Now().Unix()
	got := clockSeconds(t, g.Next())
	if got < before || got > time.Now().Unix() {
		t.Fatalf("msg_id seconds = %d, want the current second (%d..)", got, before)
	}
}

// Every protocol-time reader on a Session follows SetClock: outbound IDs, the
// inbound validator and salt comparisons all key off the injected clock.
func TestSessionSetClockDrivesProtocolTime(t *testing.T) {
	clk := &fakeClock{}
	base := time.Unix(1_700_000_000, 0)
	clk.set(base)

	sess, err := NewSession(DataCenter{ID: 2}, newTestStorage(), "test", "0.1", "en", "en")
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	sess.SetClock(clk)

	if got := clockSeconds(t, sess.msgFactory.AllocateMsgID()); got != base.Unix() {
		t.Fatalf("allocated msg_id seconds = %d, want the injected clock's %d", got, base.Unix())
	}

	// An inbound frame stamped at the injected clock's "now" — years away
	// from real time — validates. Against the system clock it would be
	// rejected as older than the replay window.
	stampedAt := base.Unix()
	if ok, reason := sess.msgIDValidator.CheckWithReason(stampedAt<<32 | 1); !ok {
		t.Fatalf("inbound msg_id at the injected clock's time was rejected: %s", reason)
	}

	// Now() is the injected clock plus the learned offset.
	sess.SetServerTime(base.Add(90 * time.Second))
	if got := sess.Now().Unix(); got != base.Unix()+90 {
		t.Fatalf("Session.Now() seconds = %d, want %d", got, base.Unix()+90)
	}
	// ...and the validator compares against that same reference.
	if ok, _ := sess.msgIDValidator.CheckWithReason((base.Unix()+120)<<32 | 3); !ok {
		t.Fatal("inbound msg_id within the shifted window was rejected")
	}
}

func TestSessionSetClockNilSelectsSystemClock(t *testing.T) {
	sess, err := NewSession(DataCenter{ID: 2}, newTestStorage(), "test", "0.1", "en", "en")
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	sess.SetClock(&fakeClock{base: time.Unix(1_600_000_000, 0)})
	sess.SetClock(nil)
	before := time.Now().Unix()
	if got := clockSeconds(t, sess.msgFactory.AllocateMsgID()); got < before || got > time.Now().Unix() {
		t.Fatalf("msg_id seconds after SetClock(nil) = %d, want the current second", got)
	}
}

// The handshake's unauthenticated frames are stamped from the Auth clock.
func TestAuthClockStampsHandshakeFrames(t *testing.T) {
	stamp := time.Unix(1_700_000_000, 1234_567_000)
	var buf bytes.Buffer
	if err := packUnencrypted(&buf, []byte{1, 2, 3}, stamp); err != nil {
		t.Fatalf("packUnencrypted: %v", err)
	}
	wantMsgID := stamp.Unix()<<32 | int64(stamp.Nanosecond()&^3)
	if got := binary.LittleEndian.Uint64(buf.Bytes()[8:16]); got != uint64(wantMsgID) {
		t.Fatalf("handshake msg_id = %#x, want %#x", got, wantMsgID)
	}

	auth := &Auth{}
	auth.SetClock(&fakeClock{base: stamp})
	if !auth.now().Equal(stamp) {
		t.Fatalf("Auth.now() = %v, want %v", auth.now(), stamp)
	}
	auth.SetClock(nil)
	if auth.now().Year() != time.Now().Year() {
		t.Fatal("Auth.SetClock(nil) did not restore the system clock")
	}
}
