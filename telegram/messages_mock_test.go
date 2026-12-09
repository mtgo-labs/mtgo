package telegram

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/mtgo-labs/mtgo/tg"
)

type mockMessagesInvoker struct {
	mu      sync.Mutex
	t       testing.TB
	calls   []tg.TLObject
	results map[uint32]tg.TLObject
	pages   map[uint32][]tg.TLObject
	lastSig string
	repeats int
}

func newMockMessagesInvoker(t testing.TB) *mockMessagesInvoker {
	return &mockMessagesInvoker{
		t:       t,
		results: make(map[uint32]tg.TLObject),
		pages:   make(map[uint32][]tg.TLObject),
	}
}

func (m *mockMessagesInvoker) RPCInvoke(ctx context.Context, input tg.TLObject, decode func(*tg.Reader) (tg.TLObject, error)) (tg.TLObject, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, input)
	// A listing that requests the same page forever is a pagination bug;
	// fail the test instead of hanging it.
	sig := fmt.Sprintf("%#v", input)
	if sig == m.lastSig {
		m.repeats++
	} else {
		m.lastSig, m.repeats = sig, 0
	}
	if m.repeats >= 5 {
		m.t.Fatalf("RPC %T repeated 5 times: the listing does not advance", input)
	}
	if pages, ok := m.pages[input.ConstructorID()]; ok && len(pages) > 0 {
		result := pages[0]
		if len(pages) > 1 {
			m.pages[input.ConstructorID()] = pages[1:]
		}
		return result, nil
	}
	if result, ok := m.results[input.ConstructorID()]; ok {
		return result, nil
	}
	return updatesWithMessage(), nil
}

func (m *mockMessagesInvoker) RPCInvokeRaw(_ context.Context, _ tg.TLObject) ([]byte, error) {
	return nil, nil
}

func (m *mockMessagesInvoker) lastCall() tg.TLObject {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.calls) == 0 {
		m.t.Fatal("no RPC calls recorded")
	}
	return m.calls[len(m.calls)-1]
}

func (m *mockMessagesInvoker) callCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.calls)
}

// callAt returns the recorded RPC call at index i.
func (m *mockMessagesInvoker) callAt(t testing.TB, i int) tg.TLObject {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	if i >= len(m.calls) {
		t.Fatalf("call %d not recorded: %d calls", i, len(m.calls))
	}
	return m.calls[i]
}

func (m *mockMessagesInvoker) setResult(constructorID uint32, result tg.TLObject) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.results[constructorID] = result
}

// setResultPages queues the pages a paged listing returns, in order. The last
// page repeats, so it must exhaust the listing (empty next offset).
func (m *mockMessagesInvoker) setResultPages(constructorID uint32, pages ...tg.TLObject) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pages[constructorID] = pages
}

func newClientWithMock(t testing.TB) (*Client, *mockMessagesInvoker) {
	c, _ := NewClient(1, "test", nil)
	c.state.setConnected(true)
	inv := newMockMessagesInvoker(t)
	c.testInvoker = inv
	return c, inv
}

func updatesWithMessage() tg.TLObject {
	return &tg.Updates{
		Updates: []tg.UpdateClass{
			&tg.UpdateNewMessage{
				Message: &tg.Message{
					ID:     1,
					PeerID: &tg.PeerChannel{ChannelID: 10},
				},
			},
		},
		Users: []tg.UserClass{},
		Chats: []tg.ChatClass{},
	}
}
