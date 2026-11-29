package ntp

import (
	"context"
	"encoding/binary"
	"errors"
	"math/rand/v2"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// fakeServer answers SNTP requests on a loopback port. respond builds the
// reply for a request received at received; a nil reply drops the request.
func fakeServer(t *testing.T, respond func(req header, received time.Time) []byte) string {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { pc.Close() })
	go func() {
		buf := make([]byte, 512)
		for {
			n, addr, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			if n < packetSize {
				continue
			}
			if reply := respond(decodeHeader(buf[:n]), time.Now()); reply != nil {
				_, _ = pc.WriteTo(reply, addr)
			}
		}
	}()
	return pc.LocalAddr().String()
}

func decodeHeader(b []byte) header {
	return header{
		liVnMode:       b[0],
		stratum:        b[1],
		poll:           b[2],
		precision:      b[3],
		rootDelay:      binary.BigEndian.Uint32(b[4:8]),
		rootDispersion: binary.BigEndian.Uint32(b[8:12]),
		referenceID:    binary.BigEndian.Uint32(b[12:16]),
		reference:      binary.BigEndian.Uint64(b[16:24]),
		originate:      binary.BigEndian.Uint64(b[24:32]),
		receive:        binary.BigEndian.Uint64(b[32:40]),
		transmit:       binary.BigEndian.Uint64(b[40:48]),
	}
}

// synced is a healthy stratum-2 server whose clock reads skew ahead of real
// time. mutate can corrupt the reply afterwards.
func synced(skew time.Duration, mutate func(*header)) func(header, time.Time) []byte {
	return func(req header, received time.Time) []byte {
		now := received.Add(skew)
		stamp := encodeTimestamp(now)
		reply := header{
			liVnMode:  0x24, // LI = 0, version 4, mode 4 (server)
			stratum:   2,
			reference: stamp,
			originate: req.transmit,
			receive:   stamp,
			transmit:  stamp,
		}
		if mutate != nil {
			mutate(&reply)
		}
		return reply.bytes()
	}
}

const tolerance = 2 * time.Second

func TestClockAdoptsServerOffset(t *testing.T) {
	const skew = 90 * time.Second
	clock, err := New(t.Context(), Options{Servers: []string{fakeServer(t, synced(skew, nil))}})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if got := clock.Offset() - skew; got > tolerance || got < -tolerance {
		t.Fatalf("Offset = %s, want %s ± %s", clock.Offset(), skew, tolerance)
	}
	// Compare wall time only: Now keeps the system clock's monotonic reading,
	// which time.Until would otherwise prefer.
	if got := time.Until(clock.Now().Round(0)); got-skew > tolerance || skew-got > tolerance {
		t.Fatalf("Now() - time.Now() = %s, want %s ± %s", got, skew, tolerance)
	}
	if d := clock.Delay(); d < 0 || d > tolerance {
		t.Fatalf("Delay = %s, want a sub-second loopback exchange", d)
	}
}

// With no reachable server New fails; unreachable servers are never waited
// on beyond Options.Timeout.
func TestNewFailsWithoutUsableServer(t *testing.T) {
	drop := fakeServer(t, func(header, time.Time) []byte { return nil })
	started := time.Now()
	if _, err := New(t.Context(), Options{Servers: []string{drop}, Timeout: 200 * time.Millisecond}); err == nil {
		t.Fatal("New succeeded without a usable server")
	}
	if waited := time.Since(started); waited > 5*time.Second {
		t.Fatalf("New waited %s for an unresponsive server", waited)
	}
}

func TestClockSkipsUnusableServers(t *testing.T) {
	const skew = 30 * time.Second
	drop := fakeServer(t, func(header, time.Time) []byte { return nil })
	good := fakeServer(t, synced(skew, nil))
	clock, err := New(t.Context(), Options{Servers: []string{drop, good}, Timeout: 200 * time.Millisecond})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if got := clock.Offset() - skew; got > tolerance || got < -tolerance {
		t.Fatalf("Offset = %s, want the second server's %s", clock.Offset(), skew)
	}
}

func TestSyncRejectsUnusableReplies(t *testing.T) {
	sent := encodeTimestamp(time.Now())
	// replyOf answers the request carrying sent, then applies mutate.
	replyOf := func(mutate func(*header)) []byte {
		return synced(0, mutate)(header{transmit: sent}, time.Now())
	}
	tests := map[string]struct {
		reply []byte
		want  string
	}{
		"short reply":      {reply: make([]byte, 40), want: "short reply"},
		"client mode":      {reply: replyOf(func(h *header) { h.liVnMode = 0x23 }), want: "not a server reply"},
		"kiss of death":    {reply: replyOf(func(h *header) { h.stratum = 0 }), want: "kiss of death"},
		"reserved stratum": {reply: replyOf(func(h *header) { h.stratum = 16 }), want: "invalid stratum"},
		"unsynchronized":   {reply: replyOf(func(h *header) { h.transmit = 0 }), want: "unsynchronized"},
		"reply to another": {reply: replyOf(func(h *header) { h.originate = sent + 1 }), want: "another request"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := parseResponse(tt.reply, sent)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("parseResponse = %v, want an error mentioning %q", err, tt.want)
			}
		})
	}
	// Left untouched, the same reply is accepted.
	if _, err := parseResponse(replyOf(nil), sent); err != nil {
		t.Fatalf("parseResponse rejected a healthy reply: %v", err)
	}
}

func TestSyncFailureKeepsOffset(t *testing.T) {
	const skew = 45 * time.Second
	var healthy atomic.Bool
	healthy.Store(true)
	addr := fakeServer(t, func(req header, received time.Time) []byte {
		if !healthy.Load() {
			return synced(0, func(h *header) { h.stratum = 0 })(req, received)
		}
		return synced(skew, nil)(req, received)
	})
	clock, err := New(t.Context(), Options{Servers: []string{addr}})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	healthy.Store(false)
	if err := clock.Sync(t.Context()); err == nil {
		t.Fatal("Sync succeeded against a kiss-of-death server")
	}
	if got := clock.Offset() - skew; got > tolerance || got < -tolerance {
		t.Fatalf("Offset after a failed sync = %s, want the last good %s", clock.Offset(), skew)
	}
}

func TestRunResyncsUntilCancelled(t *testing.T) {
	var skew atomic.Int64
	skew.Store(int64(30 * time.Second))
	addr := fakeServer(t, func(req header, received time.Time) []byte {
		return synced(time.Duration(skew.Load()), nil)(req, received)
	})
	clock, err := New(t.Context(), Options{Servers: []string{addr}, Interval: 20 * time.Millisecond})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	skew.Store(int64(75 * time.Second))

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		clock.Run(ctx)
		close(done)
	}()

	deadline := time.Now().Add(5 * time.Second)
	for clock.Offset()-75*time.Second > tolerance && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := clock.Offset() - 75*time.Second; got > tolerance {
		t.Fatalf("Offset = %s after Run resynced, want 75s", clock.Offset())
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after its context was cancelled")
	}
}

func TestTimestampRoundTrip(t *testing.T) {
	base := time.Unix(1_700_000_000, 0)
	for range 1000 {
		want := base.Add(time.Duration(rand.Int64N(int64(24 * time.Hour))))
		// NTP fractions resolve to about 2.3ns and the conversion floors twice,
		// so a round trip lands within a few nanoseconds below the original.
		got := decodeTimestamp(encodeTimestamp(want))
		if d := got.Sub(want); d > 0 || d < -5*time.Nanosecond {
			t.Fatalf("round trip of %v gave %v (off by %s)", want, got, d)
		}
	}
}

func TestSyncReportsEveryServer(t *testing.T) {
	drop := fakeServer(t, func(header, time.Time) []byte { return nil })
	_, err := New(t.Context(), Options{Servers: []string{drop, "127.0.0.1:1"}, Timeout: 200 * time.Millisecond})
	if err == nil {
		t.Fatal("New succeeded without a usable server")
	}
	// Both attempts are reported so the operator sees every server tried.
	var joined interface{ Unwrap() []error }
	if !errors.As(err, &joined) || len(joined.Unwrap()) != 2 {
		t.Fatalf("New error = %v, want one entry per server", err)
	}
}
