package telegram

import (
	"testing"
	"time"

	"github.com/mtgo-labs/mtgo/internal/session"
	"github.com/mtgo-labs/mtgo/internal/storage"
	"github.com/mtgo-labs/mtgo/internal/transport"
)

// fixedClock reports one instant, standing in for a calibrated clock whose
// time differs from the system clock.
type fixedClock struct{ now time.Time }

func (f fixedClock) Now() time.Time { return f.now }

func TestConfigClockAppliesToClientSessions(t *testing.T) {
	stamp := time.Unix(1_700_000_000, 0)
	c, err := NewClient(1, "hash", &Config{Clock: fixedClock{now: stamp}})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if !c.now().Equal(stamp) {
		t.Fatalf("client now = %v, want the configured clock's %v", c.now(), stamp)
	}

	// Every session the client builds derives its protocol time from it.
	sess, err := c.newSession(session.DataCenter{ID: 2}, storage.NewMemory())
	if err != nil {
		t.Fatalf("newSession: %v", err)
	}
	if got := sess.Now(); !got.Equal(stamp) {
		t.Fatalf("session now = %v, want %v", got, stamp)
	}
}

func TestClientWithoutClockUsesSystemClock(t *testing.T) {
	c, err := NewClient(1, "hash", nil)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if d := time.Until(c.now()); d > time.Second || d < -time.Second {
		t.Fatalf("client now differs from the system clock by %s", d)
	}
}

// End to end: a client whose clock runs ahead of the system clock connects
// normally, and its live session reports the configured time.
func TestConfigClockReachesConnectedSession(t *testing.T) {
	ahead := 30 * time.Second
	authKey := make([]byte, 256)
	srv, err := newTestServer(authKey)
	if err != nil {
		t.Fatalf("newTestServer: %v", err)
	}
	defer srv.Close()
	// No injected test session here: the client must build its own session,
	// which is the path Config.Clock has to reach.
	st := NewMemoryStorage()
	if err := st.SetAuthKey(authKey); err != nil {
		t.Fatalf("SetAuthKey: %v", err)
	}
	_ = st.SetDCID(2)
	client, err := NewClient(1, "hash", &Config{NoUpdates: true, Clock: advancingClock{skew: ahead}})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer client.Close()
	client.cfg.TransportMode = TransportModeIntermediate
	client.setTestStorage(st)
	client.setTestDialer(transport.Dialer(&testServerDialer{addr: srv.Addr()}))

	if err := client.Connect(5 * time.Second); err != nil {
		t.Fatalf("connect with a clock %s ahead: %v", ahead, err)
	}
	if !waitFor(client.IsConnected) {
		t.Fatal("client did not become connected")
	}
	sess := client.Session()
	if sess == nil {
		t.Fatal("no session after connect")
	}
	// The test server stamps its frames with the system clock, behind this
	// session's; the forward-only passive correction leaves the offset at 0,
	// so the session reports the configured clock's time.
	want := time.Now().Add(ahead)
	if d := sess.Now().Round(0).Sub(want); d > time.Second || d < -time.Second {
		t.Fatalf("connected session reports %s, want about the configured clock's %s", sess.Now().Round(0), want.Round(0))
	}
}

// advancingClock is a calibrated clock: the system clock plus a fixed skew.
type advancingClock struct {
	skew time.Duration
}

func (a advancingClock) Now() time.Time { return time.Now().Add(a.skew) }

func waitFor(cond func() bool) bool {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return cond()
}
