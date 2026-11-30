package session

import (
	"testing"
	"time"
)

// --- Container tracker ---

// benchmarkContainerIDs bounds the tracker to a small working set. Growing
// the maps by b.N made the measurement depend on b.N and on the GC.
const benchmarkContainerIDs = 1024

func BenchmarkContainerTrackerTrackContainer(b *testing.B) {
	ct := NewContainerTracker()
	childIDs := []int64{1, 2, 3, 4, 5}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		ct.TrackContainer(int64(i%benchmarkContainerIDs), childIDs)
	}
}

func BenchmarkContainerTrackerAckChild(b *testing.B) {
	ct := NewContainerTracker()
	childIDs := []int64{1, 2, 3, 4, 5}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		// Acknowledge each child in turn; the container is re-tracked once
		// fully acknowledged, so every call finds a live entry.
		if i%len(childIDs) == 0 {
			ct.TrackContainer(100, childIDs)
		}
		ct.AckChild(childIDs[i%len(childIDs)])
	}
}

// --- Pending manager ---

func BenchmarkPendingRegisterResolve(b *testing.B) {
	pm := NewPendingManager()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		h, _ := pm.Register(int64(i), false)
		pm.Resolve(int64(i), nil)
		_ = h
	}
}

func BenchmarkPendingRegisterCancel(b *testing.B) {
	pm := NewPendingManager()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		pm.Register(int64(i), false)
		pm.Cancel(int64(i))
	}
}

// --- Salt manager ---

func BenchmarkSaltManagerLoad(b *testing.B) {
	sm := newSaltManager(time.Now)
	sm.StoreSimple(0xABCDEF)
	b.ReportAllocs()
	for b.Loop() {
		sm.Load()
	}
}

// --- Msg ID generator ---

func BenchmarkMsgFactoryAllocateMsgID(b *testing.B) {
	mf := NewMsgFactory(time.Now())
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		mf.AllocateMsgID()
	}
}

func BenchmarkMsgFactoryAllocateSeqNo(b *testing.B) {
	mf := NewMsgFactory(time.Now())
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		mf.AllocateSeqNo(true)
	}
}

// --- Msg ID validator ---

// BenchmarkMsgIDValidatorCheck has two paths. The accept path must use a
// fresh server-originated (odd) msg_id per call: an even one is rejected at
// the parity check and a repeated one at the replay check, so either would
// measure a rejection instead.
func BenchmarkMsgIDValidatorCheck(b *testing.B) {
	const serverTime = 1700000000
	firstID := int64(serverTime)<<32 | 1
	b.Run("accept", func(b *testing.B) {
		v := newMsgIDValidator(func() int64 { return serverTime })
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if !v.Check(firstID + int64(i)*4) {
				b.Fatal("a fresh server msg_id was rejected")
			}
		}
	})
	b.Run("replay", func(b *testing.B) {
		v := newMsgIDValidator(func() int64 { return serverTime })
		v.Check(firstID)
		b.ReportAllocs()
		for b.Loop() {
			if v.Check(firstID) {
				b.Fatal("a replayed msg_id was accepted")
			}
		}
	})
}

// --- DC option pool ---

func BenchmarkDCOptionPoolFindBest(b *testing.B) {
	pool := NewDCOptionPool(2, 5*time.Minute)
	pool.AddOption(DataCenter{ID: 2})
	pool.AddOption(DataCenter{ID: 2, IPv6: true})
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_, _ = pool.FindBest()
	}
}

// --- Warm connection pool ---

type benchmarkCloser struct{}

func (*benchmarkCloser) Close() error { return nil }

func BenchmarkConnectionPoolMiss(b *testing.B) {
	pool := NewConnectionPool(10 * time.Second)
	b.Cleanup(pool.Close)
	endpoint := DataCenter{ID: 2}
	b.ReportAllocs()
	for b.Loop() {
		_, _ = pool.Get(endpoint.ID, endpoint)
	}
}

func BenchmarkConnectionPoolPutGet(b *testing.B) {
	pool := NewConnectionPool(10 * time.Second)
	b.Cleanup(pool.Close)
	endpoint := DataCenter{ID: 2}
	conn := &benchmarkCloser{}
	b.ReportAllocs()
	for b.Loop() {
		pool.Put(endpoint.ID, endpoint, conn)
		_, _ = pool.Get(endpoint.ID, endpoint)
	}
}
