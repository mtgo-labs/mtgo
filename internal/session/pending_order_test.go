package session

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/mtgo-labs/mtgo/tg"
)

// A caller released by Done must already see its own call as no longer
// pending: Count and the HasAny* views are updated before the waiter is
// released, on every completion path. The observation races with the
// resolver, so it is repeated many times per path.
func TestPendingWaiterNeverSeesItsOwnCallAsPending(t *testing.T) {
	boilerplate := errors.New("session closed")
	paths := []struct {
		name string
		raw  bool                               // register a raw waiter
		run  func(pm *PendingManager, id int64) // completes every registered call
	}{
		{"Resolve", false, func(pm *PendingManager, id int64) { pm.Resolve(id, &tg.Pong{MsgID: id}) }},
		{"ResolveRaw", false, func(pm *PendingManager, id int64) { pm.ResolveRaw(id, []byte("r")) }},
		{"Reject", false, func(pm *PendingManager, id int64) { pm.Reject(id, boilerplate) }},
		{"ResolveRPCResult", true, func(pm *PendingManager, id int64) { pm.ResolveRPCResult(id, []byte("r")) }},
		{"RejectAll", false, func(pm *PendingManager, _ int64) { pm.RejectAll(boilerplate) }},
	}
	for _, path := range paths {
		t.Run(path.name, func(t *testing.T) {
			var sawPending atomic.Int64
			for id := int64(1); id <= 5000; id++ {
				pm := NewPendingManager()
				h, err := pm.Register(id, path.raw)
				if err != nil {
					t.Fatalf("Register: %v", err)
				}
				var wg sync.WaitGroup
				wg.Add(1)
				go func() {
					defer wg.Done()
					<-h.Done()
					if pm.Count() != 0 || pm.HasAny() {
						sawPending.Add(1)
					}
				}()
				path.run(pm, id)
				wg.Wait()
			}
			if n := sawPending.Load(); n != 0 {
				t.Fatalf("%d of 5000 waiters saw their completed call still counted as pending", n)
			}
		})
	}
}

// Count and the raw/decoded views move together across mixed registrations.
func TestPendingCountersBalanceAfterMixedCompletion(t *testing.T) {
	pm := NewPendingManager()
	const n = 300
	for id := int64(1); id <= n; id++ {
		if _, err := pm.Register(id, id%2 == 0); err != nil {
			t.Fatalf("Register: %v", err)
		}
	}
	if pm.Count() != n || !pm.HasAnyRaw() || !pm.HasAnyDecoded() {
		t.Fatalf("after registering: count %d, raw %v, decoded %v", pm.Count(), pm.HasAnyRaw(), pm.HasAnyDecoded())
	}
	for id := int64(1); id <= n; id++ {
		switch id % 4 {
		case 0:
			pm.ResolveRaw(id, nil)
		case 1:
			pm.Resolve(id, &tg.Pong{MsgID: id})
		case 2:
			pm.Reject(id, errors.New("x"))
		default:
			pm.Cancel(id)
		}
	}
	if pm.Count() != 0 || pm.HasAny() || pm.HasAnyRaw() || pm.HasAnyDecoded() {
		t.Fatalf("after completing everything: count %d, any %v, raw %v, decoded %v",
			pm.Count(), pm.HasAny(), pm.HasAnyRaw(), pm.HasAnyDecoded())
	}
}
