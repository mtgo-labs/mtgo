package telegram

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mtgo-labs/mtgo/tg"
)

type uploadPoolCreation struct {
	done   chan struct{}
	cancel context.CancelFunc
	err    error
}

// uploadSessionPool manages N independent MTProto sessions on the home DC for
// parallel file transfers (uploads and same-DC downloads). Each session shares
// the main session's permanent auth key (no DH exchange) but has its own TCP
// connection and unique session ID — the "shifted session" pattern used by
// Telegram Desktop. PFS is intentionally disabled, matching mtcute's design:
// "we do not set temp auth keys for media connections, as they are ephemeral
// and dc-bound."
type uploadSessionPool struct {
	creating  *uploadPoolCreation
	replacing map[int]*uploadPoolCreation
	closed    bool
	mu        sync.RWMutex
	entries   []*dcSessionEntry
	client    *Client
	size      int
}

func newUploadSessionPool(client *Client, size int) *uploadSessionPool {
	return &uploadSessionPool{
		client: client,
		size:   size,
	}
}

// ensureCreated lazily creates the pool sessions. It is safe to call
// concurrently; the first caller creates the pool, subsequent callers reuse it.
func (p *uploadSessionPool) ensureCreated(ctx context.Context) error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return ErrNotConnected
	}
	if len(p.entries) >= p.size {
		p.mu.Unlock()
		return nil
	}
	if creation := p.creating; creation != nil {
		p.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-creation.done:
			return creation.err
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	creation := &uploadPoolCreation{done: make(chan struct{}), cancel: cancel}
	p.creating = creation
	needed := p.size - len(p.entries)
	p.mu.Unlock()
	defer cancel()

	// Network setup must not hold the pool mutex: shutdown needs to cancel it.
	errCh := make(chan error, needed)
	entryCh := make(chan *dcSessionEntry, needed)
	var wg sync.WaitGroup
	for range needed {
		wg.Add(1)
		go func() {
			defer wg.Done()
			entry, err := p.client.createUploadSession(ctx)
			if err != nil {
				errCh <- err
				return
			}
			entryCh <- entry
		}()
	}
	wg.Wait()
	close(errCh)
	close(entryCh)

	firstErr := ctx.Err()
	for err := range errCh {
		if firstErr == nil {
			firstErr = err
		}
	}
	p.mu.Lock()
	if p.closed && firstErr == nil {
		firstErr = ErrNotConnected
	}
	if firstErr == nil {
		for entry := range entryCh {
			p.entries = append(p.entries, entry)
		}
	}
	p.mu.Unlock()
	if firstErr != nil {
		for entry := range entryCh {
			entry.close()
		}
		firstErr = fmt.Errorf("upload pool: %w", firstErr)
	}
	p.mu.Lock()
	creation.err = firstErr
	p.creating = nil
	close(creation.done)
	p.mu.Unlock()
	return firstErr
}

// rpcClients returns one RPC client per pool entry.
func (p *uploadSessionPool) rpcClients() []*tg.RPCClient {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if len(p.entries) == 0 {
		return nil
	}
	rpcs := make([]*tg.RPCClient, len(p.entries))
	for i, e := range p.entries {
		rpcs[i] = e.rpc
	}
	return rpcs
}

// close terminates all pool sessions.
func (p *uploadSessionPool) close() {
	p.mu.Lock()
	p.closed = true
	if p.creating != nil {
		p.creating.cancel()
	}
	for _, creation := range p.replacing {
		creation.cancel()
	}
	entries := p.entries
	p.entries = nil
	p.mu.Unlock()
	for _, entry := range entries {
		entry.close()
	}
}

// entry returns the pool entry at idx, or nil if out of range.
func (p *uploadSessionPool) entry(idx int) *dcSessionEntry {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if idx < 0 || idx >= len(p.entries) {
		return nil
	}
	return p.entries[idx]
}

// isAlive reports whether the entry has a live session.
func (e *dcSessionEntry) isAlive() bool {
	return e != nil && !e.retired.Load() && e.sess != nil && e.sess.IsConnected()
}

// tryReplace coalesces concurrent replacements of the same dead entry.
func (p *uploadSessionPool) tryReplace(ctx context.Context, idx int) {
	p.mu.Lock()
	if p.closed || idx < 0 || idx >= len(p.entries) {
		p.mu.Unlock()
		return
	}
	current := p.entries[idx]
	if current.isAlive() {
		p.mu.Unlock()
		return
	}
	if creation := p.replacing[idx]; creation != nil {
		p.mu.Unlock()
		select {
		case <-ctx.Done():
		case <-creation.done:
		}
		return
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	creation := &uploadPoolCreation{done: make(chan struct{}), cancel: cancel}
	if p.replacing == nil {
		p.replacing = make(map[int]*uploadPoolCreation)
	}
	p.replacing[idx] = creation
	p.mu.Unlock()

	newEntry, err := p.client.createUploadSession(ctx)
	p.mu.Lock()
	installed := err == nil && ctx.Err() == nil && !p.closed && idx < len(p.entries) && p.entries[idx] == current
	if installed {
		p.entries[idx] = newEntry
	}
	delete(p.replacing, idx)
	close(creation.done)
	p.mu.Unlock()
	if installed {
		current.close()
	} else {
		newEntry.close()
	}
}

// uploadPoolInvoker implements tg.Invoker with round-robin across pool entries,
// automatic dead-session replacement, and fallback to the main session.
type uploadPoolInvoker struct {
	pool   *uploadSessionPool
	client *Client
	next   atomic.Uint64
}

func (u *uploadPoolInvoker) RPCInvoke(ctx context.Context, input tg.TLObject, decode func(*tg.Reader) (tg.TLObject, error)) (tg.TLObject, error) {
	u.pool.mu.RLock()
	size := min(u.pool.size, len(u.pool.entries))
	u.pool.mu.RUnlock()
	for range size {
		idx := int(u.next.Add(1)-1) % size
		entry := u.pool.entry(idx)
		if !entry.isAlive() {
			u.pool.tryReplace(ctx, idx)
			entry = u.pool.entry(idx)
		}
		if !entry.isAlive() {
			continue
		}
		result, err := entry.rpc.Invoke(ctx, input, decode)
		if err == nil {
			return result, nil
		}
		if !isTransferSessionDeadErr(err) {
			return nil, err
		}
		entry.retire()
	}
	return u.client.Raw().Invoke(ctx, input, decode)
}

func (u *uploadPoolInvoker) RPCInvokeRaw(ctx context.Context, input tg.TLObject) ([]byte, error) {
	u.pool.mu.RLock()
	size := min(u.pool.size, len(u.pool.entries))
	u.pool.mu.RUnlock()
	for range size {
		idx := int(u.next.Add(1)-1) % size
		entry := u.pool.entry(idx)
		if !entry.isAlive() {
			u.pool.tryReplace(ctx, idx)
			entry = u.pool.entry(idx)
		}
		if !entry.isAlive() {
			continue
		}
		data, err := entry.rpc.InvokeWithRawResult(ctx, input)
		if err == nil {
			return data, nil
		}
		if !isTransferSessionDeadErr(err) {
			return nil, err
		}
		entry.retire()
	}
	return u.client.Raw().InvokeWithRawResult(ctx, input)
}

// rpcClient returns a single RPC client that wraps the pool invoker,
// providing automatic round-robin and dead-session replacement.
func (p *uploadSessionPool) rpcClient() *tg.RPCClient {
	return tg.NewRPCClient(&uploadPoolInvoker{pool: p, client: p.client})
}

// ensureHomeTransferPool returns a pool of size shared-auth-key sessions on
// the home DC for parallel transfers. The pool is cached on the client and
// grows on demand when a later transfer requests more workers. Creation is
// serialized under transferPoolMu, so concurrent callers never duplicate
// sessions.
func (c *Client) ensureHomeTransferPool(ctx context.Context, size int) (*uploadSessionPool, error) {
	size = clampTransferWorkers(size)
	c.transferPoolMu.Lock()
	defer c.transferPoolMu.Unlock()
	if c.downloadPool == nil {
		c.downloadPool = newUploadSessionPool(c, size)
	}
	c.downloadPool.mu.Lock()
	if c.downloadPool.size < size {
		c.downloadPool.size = size
	}
	c.downloadPool.mu.Unlock()
	if err := c.downloadPool.ensureCreated(ctx); err != nil {
		return nil, err
	}
	return c.downloadPool, nil
}

// replaceTransferPoolEntry replaces a dead download-pool session at workerIdx
// with a fresh shared-key session. Returns nil,false when no download pool
// exists or the replacement could not be created; callers should fall back to
// the main session.
func (c *Client) replaceTransferPoolEntry(ctx context.Context, workerIdx int) (*tg.RPCClient, bool) {
	c.transferPoolMu.Lock()
	pool := c.downloadPool
	c.transferPoolMu.Unlock()
	if pool == nil {
		return nil, false
	}
	if e := pool.entry(workerIdx); e == nil || !e.isAlive() {
		pool.tryReplace(ctx, workerIdx)
	}
	if e := pool.entry(workerIdx); e != nil && e.isAlive() {
		return e.rpc, true
	}
	return nil, false
}

// createUploadSession creates a single transfer session on the home DC that
// shares the main session's permanent auth key. No DH exchange, no PFS,
// no auth export — the key is copied directly from the main session. The
// session ID is freshly random per session, so the server never sees the same
// (auth key, session ID) pair on two connections and AUTH_KEY_DUPLICATED
// cannot occur.
func (c *Client) createUploadSession(ctx context.Context) (*dcSessionEntry, error) {
	homeDC := c.homeDC()
	if homeDC == 0 {
		return nil, ErrNotConnected
	}

	c.mu.RLock()
	mainSess := c.session
	c.mu.RUnlock()
	if mainSess == nil {
		return nil, ErrNotConnected
	}

	authKey := mainSess.AuthKey()
	if len(authKey) == 0 {
		return nil, errors.New("upload pool: main session has no auth key")
	}
	serverSalt := mainSess.ServerSalt()
	baseDC, err := c.resolveDataCenter(homeDC)
	if err != nil {
		return nil, fmt.Errorf("upload pool: %w", err)
	}
	dc := baseDC.TransferDataCenter()
	if c.floodGate != nil {
		if err := c.floodGate.wait(ctx); err != nil {
			return nil, err
		}
	}

	// Dial the home DC's media-only endpoint when available: bulk transfers
	// on the main API endpoint get throttled and culled by the frontends
	// (Telegram exposes dedicated media subnets for file traffic).
	sessionTp, err := c.dialTCPTransportContext(ctx, dc, 15*time.Second)
	if err != nil {
		return nil, fmt.Errorf("upload pool: transport DC %d: %w", homeDC, err)
	}

	// Create storage with the main session's auth key so the new session
	// can encrypt/decrypt without a fresh DH exchange.
	dcStorage := NewMemoryStorage()
	if err := dcStorage.SetAuthKey(authKey); err != nil {
		sessionTp.Close()
		return nil, fmt.Errorf("upload pool: set auth key: %w", err)
	}

	sess, err := c.newSession(dc, dcStorage)
	if err != nil {
		sessionTp.Close()
		return nil, fmt.Errorf("upload pool: create session: %w", err)
	}

	// Wire logger. Do NOT wire reconnect hooks — upload sessions are
	// ephemeral and dc-bound.
	if c.Log != nil {
		sess.SetLogger(c.Log)
	}
	sess.SetUpdateHandler(func(obj tg.TLObject) {})
	sess.SetServerSalt(serverSalt)
	sess.SetServerTime(c.now())

	if err := sess.Connect(sessionTp, 15*time.Second); err != nil {
		sessionTp.Close()
		return nil, fmt.Errorf("upload pool: connect DC %d: %w", homeDC, err)
	}
	// Identify the session (invokeWithLayer+initConnection); unidentified
	// sessions are culled by the server within seconds.
	if err := c.sendTransferInitConnection(ctx, sess); err != nil {
		sess.Stop()
		sessionTp.Close()
		return nil, fmt.Errorf("upload pool DC %d: %w", homeDC, err)
	}

	c.Log.Debugf("upload session established on DC %d (%s)", homeDC, dc.Address())
	entry := newDCSessionEntry(sess, sessionTp, c)
	return entry, nil
}

// uploadPoolSize returns the number of upload sessions to create. It never
// exceeds the number of file parts (extra sessions cannot help a file with
// fewer parts than workers) and never exceeds the clamped worker count. When
// the config does not specify a size, the requested worker count is used.
func uploadPoolSize(fileSize int64, cfgSize, workers int) int {
	size := cfgSize
	if size <= 0 {
		size = workers
	}
	size = clampTransferWorkers(size)
	parts := int(fileSize / int64(uploadPartSize))
	if parts < 1 {
		parts = 1
	}
	return min(size, parts)
}
