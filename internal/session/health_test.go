package session

import (
	"testing"
	"time"
)

func TestSessionRTTEstimatorAndAdaptiveTimeout(t *testing.T) {
	s, err := NewSession(DataCenter{ID: 2}, newTestStorage(), "test", "1", "en", "en")
	if err != nil {
		t.Fatal(err)
	}
	s.SetPongTimeout(30 * time.Second)

	var callbackRTT, callbackVariation time.Duration
	s.SetOnRTT(func(rtt, variation time.Duration) {
		callbackRTT = rtt
		callbackVariation = variation
	})
	s.recordPingRTT(100 * time.Millisecond)

	rtt := time.Duration(s.rttEWMA.Load())
	variation := time.Duration(s.rttVariance.Load())
	if rtt != 100*time.Millisecond || variation != 50*time.Millisecond {
		t.Fatalf("first RTT sample = %v/%v, want 100ms/50ms", rtt, variation)
	}
	if s.lastPong.Load() == 0 {
		t.Fatal("last pong was not recorded")
	}
	if callbackRTT != rtt || callbackVariation != variation {
		t.Fatalf("callback = %v/%v, estimator = %v/%v", callbackRTT, callbackVariation, rtt, variation)
	}
	if got := s.adaptivePongTimeout(); got != 30*time.Second {
		t.Fatalf("adaptive timeout = %v, want configured 30s floor", got)
	}

	s.recordPingRTT(200 * time.Millisecond)
	rtt = time.Duration(s.rttEWMA.Load())
	variation = time.Duration(s.rttVariance.Load())
	if rtt != 112500*time.Microsecond || variation != 62500*time.Microsecond {
		t.Fatalf("updated RTT sample = %v/%v", rtt, variation)
	}

	s.recordPingRTT(2 * time.Minute)
	if got := s.adaptivePongTimeout(); got <= 30*time.Second {
		t.Fatalf("adaptive timeout = %v, want RTT variation to extend configured floor", got)
	}
}

func TestRemovePingCallback(t *testing.T) {
	s, err := NewSession(DataCenter{ID: 2}, newTestStorage(), "test", "1", "en", "en")
	if err != nil {
		t.Fatal(err)
	}
	s.pingCbs = make(map[int64]chan struct{})
	s.pingCbs[42] = make(chan struct{})
	s.removePingCallback(42)
	if len(s.pingCbs) != 0 {
		t.Fatalf("ping callbacks = %d, want 0", len(s.pingCbs))
	}
}
