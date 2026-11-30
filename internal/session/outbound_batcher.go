package session

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mtgo-labs/mtgo/internal/crypto"
	"github.com/mtgo-labs/mtgo/tg"
)

// batchItem is a single outbound RPC awaiting container packing.
type batchItem struct {
	msgID   int64
	seqNo   uint32
	body    tg.TLObject
	bodyRaw []byte
	handle  *CallHandle
	timeout time.Duration
}

// OutboundBatcher coalesces multiple outbound RPCs into MTProto msg_container
// messages using a bounded coalescing window. When enabled, the Session's Send
// method delegates low-priority work to Submit, which registers a pending
// handle and queues the item. High-priority work bypasses the batcher.
//
// Ported conceptually from TDLib net/Session.h outbound container packing.
type OutboundBatcher struct {
	session *Session

	maxContainerBytes int
	coalesceWindow    time.Duration

	mu     sync.Mutex
	high   []batchItem
	low    []batchItem
	notify chan struct{}

	done      chan struct{}
	closeOnce sync.Once
	closed    bool // guarded by mu; set before done is closed
	wg        sync.WaitGroup

	// Metrics
	containersSent atomic.Int64
	messagesPacked atomic.Int64
}

// NewOutboundBatcher creates a batcher backed by the given session. The batcher
// must be Started before use and Closed when done.
func NewOutboundBatcher(s *Session, maxContainerBytes int, coalesceWindow time.Duration) *OutboundBatcher {
	if maxContainerBytes <= 0 {
		maxContainerBytes = 1 << 20 // 1 MiB
	}
	if coalesceWindow == 0 {
		coalesceWindow = 10 * time.Millisecond
	}
	return &OutboundBatcher{
		session:           s,
		maxContainerBytes: maxContainerBytes,
		coalesceWindow:    coalesceWindow,
		notify:            make(chan struct{}, 1),
		done:              make(chan struct{}),
	}
}

// Start launches the flush goroutine.
func (b *OutboundBatcher) Start() {
	b.wg.Add(1)
	go b.flushLoop()
}

// Submit registers a pending handle for msgID, queues the item, and returns the
// handle. The caller waits on handle.Done() for the server's response. Returns
// an error if the batcher is shutting down.
func (b *OutboundBatcher) Submit(ctx context.Context, msgID int64, seqNo uint32, body tg.TLObject, priority Priority, timeout time.Duration) (*CallHandle, error) {
	handle, err := b.session.pending.Register(msgID, false)
	if err != nil {
		return nil, err
	}

	bodyRaw, err := encodeBuf(body)
	if err != nil {
		b.session.pending.Cancel(msgID)
		return nil, fmt.Errorf("session: encode batched message: %w", err)
	}
	handle.StoreResendMessage(seqNo, bodyRaw)

	item := batchItem{
		msgID:   msgID,
		seqNo:   seqNo,
		body:    body,
		bodyRaw: bodyRaw,
		handle:  handle,
		timeout: timeout,
	}

	b.mu.Lock()
	if b.closed {
		// Closing: reject here so the handle does not leak (#5). Checked
		// under the lock Close drains under, so an item can neither slip
		// into a queue that will never be flushed nor miss the rejection.
		b.mu.Unlock()
		b.session.pending.Cancel(msgID)
		return nil, ErrBatcherClosed
	}
	if priority == PriorityHigh {
		b.high = append(b.high, item)
	} else {
		b.low = append(b.low, item)
	}
	b.mu.Unlock()

	// Signal the flush goroutine (non-blocking; it's buffered to 1).
	select {
	case b.notify <- struct{}{}:
	default:
	}

	return handle, nil
}

func (b *OutboundBatcher) flushLoop() {
	defer b.wg.Done()
	for {
		select {
		case <-b.done:
			return
		case <-b.notify:
			b.flush()
		}
	}
}

// flush drains the queue and sends what it finds. A lone RPC, or a queue that
// built up while nothing was being sent, goes out at once: FR-009 forbids
// adding latency to a lone RPC. The coalescing window engages only when the
// previous send was still running while more than one RPC queued behind it,
// the one case where a short wait can merge work.
func (b *OutboundBatcher) flush() {
	sendInFlight := false
	for {
		b.mu.Lock()
		queued := len(b.high) + len(b.low)
		b.mu.Unlock()
		if queued == 0 {
			return
		}
		if sendInFlight && queued > 1 && b.coalesceWindow > 0 {
			timer := time.NewTimer(b.coalesceWindow)
			select {
			case <-b.done:
				timer.Stop()
				return
			case <-timer.C:
			}
		}

		// Drain all queued items: high priority first, then low.
		b.mu.Lock()
		items := make([]batchItem, 0, len(b.high)+len(b.low))
		items = append(items, b.high...)
		items = append(items, b.low...)
		// Drop the references, so a burst of large bodies does not stay
		// reachable until the slots are reused.
		clear(b.high)
		clear(b.low)
		b.high = b.high[:0]
		b.low = b.low[:0]
		b.mu.Unlock()
		if len(items) == 0 {
			return
		}
		b.send(items)
		sendInFlight = true
	}
}

// send packs items into as few containers as maxContainerBytes allows.
func (b *OutboundBatcher) send(items []batchItem) {
	msgs := make([]*tg.MTProtoMessage, 0, len(items))
	totalSize := 0
	for _, item := range items {
		if item.handle == nil {
			continue
		}
		msg := &tg.MTProtoMessage{
			MsgID: item.msgID,
			SeqNo: item.seqNo,
			Body:  item.body,
		}
		messageSize := 16 + len(item.bodyRaw)
		if totalSize+messageSize > b.maxContainerBytes && len(msgs) > 0 {
			// Flush what we have, start a new container.
			b.packAndSend(msgs)
			msgs = msgs[:0]
			totalSize = 0
		}
		msgs = append(msgs, msg)
		totalSize += messageSize
	}

	if len(msgs) > 0 {
		b.packAndSend(msgs)
	}
}

// packAndSend packs the messages into a container (or single message if only
// one), encrypts once, and writes to the transport. Each child's pending handle
// resolves independently when the server responds.
func (b *OutboundBatcher) packAndSend(msgs []*tg.MTProtoMessage) {
	s := b.session
	s.mu.RLock()
	authKey := s.authKey
	authKeyID := s.authKeyID
	s.mu.RUnlock()

	salt := s.ensureFreshSalt(context.Background())
	if salt == 0 {
		salt = s.saltMgr.Load()
	}

	var outerBody tg.TLObject
	var msgID int64
	var seqNo uint32

	if len(msgs) == 1 {
		// Single-message path: use the child's own msgID/seqNo directly (#1).
		// The server's rpc_result references this msgID, and the pending handle
		// was registered under it.
		outerBody = msgs[0].Body
		msgID = msgs[0].MsgID
		seqNo = msgs[0].SeqNo
	} else {
		// Container path: allocate a container-level msgID.
		outerBody = &tg.MsgContainer{Messages: msgs}
		msgID = s.msgFactory.AllocateMsgID()
		seqNo = uint32(s.msgFactory.AllocateSeqNo(false))

		// Track container→child mapping for bad_msg rejection (#3).
		childIDs := make([]int64, len(msgs))
		for i, m := range msgs {
			childIDs[i] = m.MsgID
		}
		s.containerTracker.TrackContainer(msgID, childIDs)
	}

	message := &tg.MTProtoMessage{
		MsgID: msgID,
		SeqNo: seqNo,
		Body:  outerBody,
	}

	encrypted, err := crypto.Pack(message, salt, s.sessionIDBytes(), authKey, authKeyID)
	if err != nil {
		// Reject all children.
		for _, msg := range msgs {
			s.pending.Reject(msg.MsgID, err)
		}
		return
	}

	if err := s.writeEncrypted(context.Background(), encrypted, 10*time.Second); err != nil {
		for _, msg := range msgs {
			s.pending.Reject(msg.MsgID, fmt.Errorf("session: write batched message: %w", err))
		}
		return
	}

	b.containersSent.Add(1)
	b.messagesPacked.Add(int64(len(msgs)))
}

// Snapshot returns metrics for introspection (FR-020).
type OutboundSnapshot struct {
	HighDepth      int
	LowDepth       int
	ContainersSent int64
	MessagesPacked int64
}

func (b *OutboundBatcher) Snapshot() OutboundSnapshot {
	b.mu.Lock()
	hd, ld := len(b.high), len(b.low)
	b.mu.Unlock()
	return OutboundSnapshot{
		HighDepth:      hd,
		LowDepth:       ld,
		ContainersSent: b.containersSent.Load(),
		MessagesPacked: b.messagesPacked.Load(),
	}
}

// ErrBatcherClosed is returned by Submit after Close, and is the error every
// caller still queued when Close ran is released with.
var ErrBatcherClosed = errors.New("session: outbound batcher is closed")

// Close stops the flush loop. Items still queued are not sent: each is
// rejected with ErrBatcherClosed, so its caller returns at once instead of
// waiting for its timeout. A batch already being written is finished.
// Idempotent.
func (b *OutboundBatcher) Close() error {
	b.closeOnce.Do(func() {
		b.mu.Lock()
		b.closed = true
		queued := make([]batchItem, 0, len(b.high)+len(b.low))
		queued = append(queued, b.high...)
		queued = append(queued, b.low...)
		clear(b.high)
		clear(b.low)
		b.high, b.low = nil, nil
		b.mu.Unlock()

		close(b.done)
		b.wg.Wait()
		for _, item := range queued {
			b.session.pending.Reject(item.msgID, ErrBatcherClosed)
		}
	})
	return nil
}

// encodeBufPool recycles bytes.Buffer allocations across TL-object
// encodeBufPool recycles bytes.Buffer allocations across TL-object
// serialization calls in the hot path (InvokeRaw, OutboundBatcher.Submit).
var encodeBufPool = sync.Pool{
	New: func() any { return new(bytes.Buffer) },
}

func encodeBuf(obj tg.TLObject) ([]byte, error) {
	buf := encodeBufPool.Get().(*bytes.Buffer)
	buf.Reset()
	defer encodeBufPool.Put(buf)

	if err := obj.Encode(buf); err != nil {
		return nil, err
	}
	out := make([]byte, buf.Len())
	copy(out, buf.Bytes())
	return out, nil
}
