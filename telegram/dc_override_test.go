package telegram

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mtgo-labs/mtgo/internal/session"
	"github.com/mtgo-labs/mtgo/tg"
	tgconv "github.com/mtgo-labs/session-converter"
)

type dcSpyStorage struct {
	*MemoryStorage
	dcReadErr error
	dcReads   atomic.Int32
	dcWrites  atomic.Int32
}

func (s *dcSpyStorage) DCID() (int, error) {
	s.dcReads.Add(1)
	if s.dcReadErr != nil {
		return 0, s.dcReadErr
	}
	return s.MemoryStorage.DCID()
}

func (s *dcSpyStorage) SetDCID(v int) error {
	s.dcWrites.Add(1)
	return s.MemoryStorage.SetDCID(v)
}

type recordingFailDialer struct {
	mu      sync.Mutex
	addrs   []string
	dialErr error
}

func (d *recordingFailDialer) Dial(_, address string, _ time.Duration) (net.Conn, error) {
	return d.DialContext(context.Background(), "tcp", address, 0)
}

func (d *recordingFailDialer) DialContext(_ context.Context, _, address string, _ time.Duration) (net.Conn, error) {
	d.mu.Lock()
	d.addrs = append(d.addrs, address)
	d.mu.Unlock()
	if d.dialErr != nil {
		return nil, d.dialErr
	}
	return nil, errors.New("dial stopped by test")
}

func (d *recordingFailDialer) dialed() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.addrs...)
}

func TestOverrideDCAccessorAndMergeConfig(t *testing.T) {
	def, err := NewClient(1, "hash", nil)
	if err != nil {
		t.Fatalf("NewClient(nil): %v", err)
	}
	if def.OverrideDC() {
		t.Fatal("default OverrideDC() = true, want false")
	}

	c, err := NewClient(1, "hash", &Config{DC: 3, OverrideDC: true})
	if err != nil {
		t.Fatalf("NewClient(override): %v", err)
	}
	if c.DC() != 3 {
		t.Fatalf("DC() = %d, want 3", c.DC())
	}
	if !c.OverrideDC() {
		t.Fatal("OverrideDC() = false, want true")
	}
}

func TestOverrideDCResolutionPriority(t *testing.T) {
	authKey := bytes.Repeat([]byte{0x7a}, 256)
	readErr := errors.New("storage dc_id unreadable")

	tests := []struct {
		name           string
		cfg            *Config
		storedDC       int
		withAuthKey    bool
		dcReadErr      error
		nilStorage     bool
		wantDC         int
		wantErr        error
		wantAnyErr     bool
		wantMaxDCReads int32
	}{
		{
			name:           "config override bypasses stored DC with auth key",
			cfg:            &Config{DC: 3, OverrideDC: true},
			storedDC:       4,
			withAuthKey:    true,
			wantDC:         3,
			wantMaxDCReads: 0,
		},
		{
			name:           "config override bypasses unreadable storage DC with auth key",
			cfg:            &Config{DC: 5, OverrideDC: true},
			withAuthKey:    true,
			dcReadErr:      readErr,
			wantDC:         5,
			wantMaxDCReads: 0,
		},
		{
			name:           "config override rejects negative DC without falling back to storage",
			cfg:            &Config{DC: -1, OverrideDC: true},
			storedDC:       4,
			wantErr:        ErrUnknownDC,
			wantMaxDCReads: 0,
		},
		{
			name:           "unset DC with OverrideDC true falls back to storage DC",
			cfg:            &Config{DC: 0, OverrideDC: true},
			storedDC:       4,
			withAuthKey:    true,
			wantDC:         4,
			wantMaxDCReads: 1,
		},
		{
			name:           "unset DC with empty storage falls back to default DC 2",
			cfg:            &Config{DC: 0, OverrideDC: true},
			storedDC:       0,
			wantDC:         2,
			wantMaxDCReads: 1,
		},
		{
			name:           "unset DC with invalid negative stored DC falls back to default DC 2",
			cfg:            &Config{DC: 0, OverrideDC: true},
			storedDC:       -3,
			wantDC:         2,
			wantMaxDCReads: 1,
		},
		{
			name:           "unset DC with nil storage falls back to default DC 2",
			cfg:            &Config{},
			nilStorage:     true,
			wantDC:         2,
			wantMaxDCReads: 0,
		},
		{
			name:           "non-override config DC still fails closed on stored auth key mismatch",
			cfg:            &Config{DC: 3, OverrideDC: false},
			storedDC:       4,
			withAuthKey:    true,
			wantAnyErr:     true,
			wantMaxDCReads: 1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c, err := NewClient(1, "hash", tc.cfg)
			if err != nil {
				t.Fatalf("NewClient: %v", err)
			}
			var spy *dcSpyStorage
			var got int
			if tc.nilStorage {
				got, err = c.initialDCID(nil)
			} else {
				base := NewMemoryStorage()
				if tc.storedDC != 0 {
					if setErr := base.SetDCID(tc.storedDC); setErr != nil {
						t.Fatalf("SetDCID: %v", setErr)
					}
				}
				if tc.withAuthKey {
					if setErr := base.SetAuthKey(authKey); setErr != nil {
						t.Fatalf("SetAuthKey: %v", setErr)
					}
				}
				spy = &dcSpyStorage{MemoryStorage: base, dcReadErr: tc.dcReadErr}
				got, err = c.initialDCID(spy)
			}
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("initialDCID error = %v, want %v", err, tc.wantErr)
				}
			} else if tc.wantAnyErr {
				if err == nil {
					t.Fatalf("initialDCID succeeded (%d), want error", got)
				}
			} else {
				if err != nil {
					t.Fatalf("initialDCID error = %v, want nil", err)
				}
				if got != tc.wantDC {
					t.Fatalf("initialDCID = %d, want %d", got, tc.wantDC)
				}
			}
			if spy != nil && spy.dcReads.Load() > tc.wantMaxDCReads {
				t.Fatalf("storage.DCID() reads = %d, want <= %d", spy.dcReads.Load(), tc.wantMaxDCReads)
			}
		})
	}
}

func TestOverrideDCInitSessionBypassesStorageDC(t *testing.T) {
	base := NewMemoryStorage()
	if err := base.SetDCID(4); err != nil {
		t.Fatalf("SetDCID: %v", err)
	}
	if err := base.SetAuthKey(bytes.Repeat([]byte{0x91}, 256)); err != nil {
		t.Fatalf("SetAuthKey: %v", err)
	}
	spy := &dcSpyStorage{MemoryStorage: base}

	c, err := NewClient(1, "hash", &Config{DC: 3, OverrideDC: true})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	sess, err := c.initSession(spy, nil)
	if err != nil {
		t.Fatalf("initSession: %v", err)
	}
	if got := sess.DC().ID; got != 3 {
		t.Fatalf("session DC = %d, want 3", got)
	}
	if got := spy.dcReads.Load(); got != 0 {
		t.Fatalf("storage.DCID() reads = %d, want 0", got)
	}
	if got := spy.dcWrites.Load(); got != 0 {
		t.Fatalf("storage.SetDCID() writes = %d, want 0", got)
	}
	if got, err := base.DCID(); err != nil || got != 4 {
		t.Fatalf("stored DC = %d, %v; want untouched 4, nil", got, err)
	}

	// Unknown DC override must fail loudly instead of falling back to Storage DC 4.
	cUnknown, err := NewClient(1, "hash", &Config{DC: 99, OverrideDC: true})
	if err != nil {
		t.Fatalf("NewClient(unknown): %v", err)
	}
	if _, err := cUnknown.initSession(spy, nil); !errors.Is(err, ErrUnknownDC) {
		t.Fatalf("initSession(unknown DC) error = %v, want ErrUnknownDC", err)
	}
	if got := spy.dcReads.Load(); got != 0 {
		t.Fatalf("storage.DCID() reads after unknown override = %d, want 0", got)
	}
}

func TestOverrideDCInitStorageUsesAuthoritativeDC(t *testing.T) {
	base := NewMemoryStorage()
	if err := base.SetDCID(4); err != nil {
		t.Fatalf("SetDCID: %v", err)
	}
	if err := base.SetAuthKey(bytes.Repeat([]byte{0x44}, 256)); err != nil {
		t.Fatalf("SetAuthKey: %v", err)
	}
	spy := &dcSpyStorage{MemoryStorage: base}

	// With OverrideDC, initStorage sets connecting state to DC 3 without reading storage DC.
	cOverride, err := NewClient(1, "hash", &Config{DC: 3, OverrideDC: true, Storage: spy})
	if err != nil {
		t.Fatalf("NewClient(override): %v", err)
	}
	if _, _, err := cOverride.initStorage(); err != nil {
		t.Fatalf("initStorage(override): %v", err)
	}
	if got := cOverride.state.DC(); got != 3 {
		t.Fatalf("connecting state DC = %d, want 3", got)
	}
	if got := spy.dcReads.Load(); got != 0 {
		t.Fatalf("storage.DCID() reads = %d, want 0", got)
	}

	// Without OverrideDC and with DC == 0, initStorage resolves DC 4 from Config.Storage.
	cStored, err := NewClient(1, "hash", &Config{Storage: spy})
	if err != nil {
		t.Fatalf("NewClient(stored): %v", err)
	}
	if _, _, err := cStored.initStorage(); err != nil {
		t.Fatalf("initStorage(stored): %v", err)
	}
	if got := cStored.state.DC(); got != 4 {
		t.Fatalf("connecting state DC = %d, want 4", got)
	}
}

func TestOverrideDCImportSessionStringIgnoresEmbeddedDC(t *testing.T) {
	s := mtgoTestSession() // DCID == 4
	str, err := tgconv.EncodeSession(s)
	if err != nil {
		t.Fatalf("EncodeSession: %v", err)
	}

	base := NewMemoryStorage()
	spy := &dcSpyStorage{MemoryStorage: base}
	c, err := NewClient(0, "", &Config{
		SessionString: str,
		DC:            3,
		OverrideDC:    true,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	if err := c.importSessionString(spy); err != nil {
		t.Fatalf("importSessionString: %v", err)
	}
	if got := spy.dcWrites.Load(); got != 0 {
		t.Fatalf("importSessionString wrote DCID %d times, want 0 while OverrideDC is active", got)
	}
	sess, err := c.initSession(spy, nil)
	if err != nil {
		t.Fatalf("initSession: %v", err)
	}
	if got := sess.DC().ID; got != 3 {
		t.Fatalf("session DC = %d, want 3", got)
	}
	if !bytes.Equal(sess.AuthKey(), s.AuthKey) {
		t.Fatal("session did not retain imported auth key")
	}
}

func TestOverrideDCReconnectUsesClientConfigDC(t *testing.T) {
	base := NewMemoryStorage()
	if err := base.SetDCID(4); err != nil {
		t.Fatalf("SetDCID: %v", err)
	}
	if err := base.SetAuthKey(bytes.Repeat([]byte{0x52}, 256)); err != nil {
		t.Fatalf("SetAuthKey: %v", err)
	}
	spy := &dcSpyStorage{MemoryStorage: base, dcReadErr: errors.New("dc_id must not be read")}

	c, err := NewClient(1, "hash", &Config{
		DC:               3,
		OverrideDC:       true,
		ReconnectEnabled: true,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	c.storage = spy
	if err := c.state.SetConnecting(3); err != nil {
		t.Fatalf("SetConnecting: %v", err)
	}
	c.state.SetConnected()
	c.state.SetReconnecting(errors.New("simulated drop"))

	dialer := &recordingFailDialer{dialErr: errors.New("stop reconnect after dial")}
	c.setTestDialer(dialer)

	err = c.reconnectOnce()
	if err == nil {
		t.Fatal("reconnectOnce succeeded, want dial error")
	}
	if got := spy.dcReads.Load(); got != 0 {
		t.Fatalf("storage.DCID() reads during reconnect = %d, want 0", got)
	}
	dialed := dialer.dialed()
	if len(dialed) == 0 {
		t.Fatal("expected reconnectOnce to attempt dialing DC 3")
	}
	wantAddr := net.JoinHostPort((session.DataCenter{ID: 3}).Address(), "443")
	for _, addr := range dialed {
		if addr != wantAddr {
			t.Fatalf("reconnect dialed %q, want %q (DC 3)", addr, wantAddr)
		}
	}
}

func TestOverrideDCGetSessionUsesActiveSessionNotStorageDC(t *testing.T) {
	base := NewMemoryStorage()
	if err := base.SetDCID(4); err != nil {
		t.Fatalf("SetDCID: %v", err)
	}
	if err := base.SetAuthKey(bytes.Repeat([]byte{0x61}, 256)); err != nil {
		t.Fatalf("SetAuthKey: %v", err)
	}
	spy := &dcSpyStorage{MemoryStorage: base}

	c, err := NewClient(1, "hash", &Config{
		DC:         3,
		OverrideDC: true,
		InMemory:   true,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	mainSess, err := session.NewSession(session.DataCenter{ID: 3}, base, "Test", "1.0", "en", "en")
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	c.mu.Lock()
	c.storage = spy
	c.session = mainSess
	c.mu.Unlock()

	var factoryDCs []int
	c.setTestSessionFactory(func(_ context.Context, dcID int, _ string, _ int, _ []byte) (*session.Session, error) {
		factoryDCs = append(factoryDCs, dcID)
		return &session.Session{}, nil
	})

	// Requesting the overridden DC (3) returns the main session without consulting storage DC (4).
	got3, err := c.GetSession(context.Background(), 3, false, false)
	if err != nil {
		t.Fatalf("GetSession(3): %v", err)
	}
	if got3 != mainSess {
		t.Fatal("GetSession(3) did not return main session")
	}
	if got := spy.dcReads.Load(); got != 0 {
		t.Fatalf("storage.DCID() reads = %d, want 0", got)
	}

	// Requesting storage's stale DC (4) must NOT return mainSess (which is on DC 3).
	got4, err := c.GetSession(context.Background(), 4, false, false)
	if err != nil {
		t.Fatalf("GetSession(4): %v", err)
	}
	if got4 == mainSess {
		t.Fatal("GetSession(4) wrongly returned DC 3 main session via stale storage DC")
	}
	if len(factoryDCs) != 1 || factoryDCs[0] != 4 {
		t.Fatalf("factory DCs = %v, want [4]", factoryDCs)
	}
	if got := spy.dcReads.Load(); got != 0 {
		t.Fatalf("storage.DCID() reads = %d, want 0", got)
	}

	// Even if mainSess has zero DC (synthetic test session), OverrideDC still wins over storage.
	c.mu.Lock()
	c.session = &session.Session{}
	c.mu.Unlock()
	gotZero3, err := c.GetSession(context.Background(), 3, false, false)
	if err != nil {
		t.Fatalf("GetSession(3, zero mainSess): %v", err)
	}
	if gotZero3 != c.Session() {
		t.Fatal("GetSession(3) with OverrideDC did not match zero-DC main session")
	}
	if got := spy.dcReads.Load(); got != 0 {
		t.Fatalf("storage.DCID() reads = %d, want 0", got)
	}
}

func TestOverrideDCExportSessionStringUsesOverrideDC(t *testing.T) {
	t.Run("mtgo1 format bypasses storage DC", func(t *testing.T) {
		base := NewMemoryStorage()
		_ = base.SetDCID(4)
		_ = base.SetAuthKey(mtgoTestKey(0x21))
		_ = base.SetAPIID(22333936)
		_ = base.SetAPIHash("89abcdef0123456789abcdef01234567")
		_ = base.SetUserID(987654321)
		spy := &dcSpyStorage{MemoryStorage: base, dcReadErr: errors.New("must not read storage DCID")}

		c, err := NewClient(22333936, "89abcdef0123456789abcdef01234567", &Config{
			DC:         3,
			OverrideDC: true,
		})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		c.mu.Lock()
		c.storage = spy
		c.mu.Unlock()

		exported, err := c.ExportSessionString()
		if err != nil {
			t.Fatalf("ExportSessionString: %v", err)
		}
		if got := spy.dcReads.Load(); got != 0 {
			t.Fatalf("storage.DCID() reads = %d, want 0", got)
		}
		decoded, _, err := tgconv.Decode(exported)
		if err != nil {
			t.Fatalf("Decode: %v", err)
		}
		if decoded.DCID != 3 {
			t.Fatalf("exported DCID = %d, want 3", decoded.DCID)
		}
	})

	t.Run("pyrogram fallback bypasses storage DC", func(t *testing.T) {
		base := NewMemoryStorage()
		_ = base.SetDCID(4)
		_ = base.SetAuthKey(mtgoTestKey(0x31))
		_ = base.SetAPIID(22333936)
		// Deliberately leave APIHash and UserID empty so MTGO1 encoding falls back.
		spy := &dcSpyStorage{MemoryStorage: base, dcReadErr: errors.New("must not read storage DCID")}

		c, err := NewClient(22333936, "hash", &Config{
			DC:         5,
			OverrideDC: true,
		})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		c.mu.Lock()
		c.storage = spy
		c.mu.Unlock()

		exported, err := c.ExportSessionString()
		if err != nil {
			t.Fatalf("ExportSessionString: %v", err)
		}
		if got := spy.dcReads.Load(); got != 0 {
			t.Fatalf("storage.DCID() reads = %d, want 0", got)
		}
		decoded, _, err := tgconv.Decode(exported)
		if err != nil {
			t.Fatalf("Decode: %v", err)
		}
		if decoded.DCID != 5 {
			t.Fatalf("exported fallback DCID = %d, want 5", decoded.DCID)
		}
	})
}

func TestOverrideDCRefreshDCOptionsUsesOverrideDC(t *testing.T) {
	base := NewMemoryStorage()
	_ = base.SetDCID(4)
	spy := &dcSpyStorage{MemoryStorage: base, dcReadErr: errors.New("must not read storage DCID")}

	c, err := NewClient(1, "hash", &Config{
		DC:         3,
		OverrideDC: true,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	c.mu.Lock()
	c.storage = spy
	c.mu.Unlock()

	inv := newMockBotRPCInvoke()
	inv.setResult((&tg.HelpGetConfigRequest{}).ConstructorID(), &tg.Config{
		ThisDC: 3,
		DCOptions: []*tg.DCOption{
			{ID: 3, IpAddress: "149.154.175.101", Port: 443},
			{ID: 4, IpAddress: "149.154.167.99", Port: 443},
		},
	})

	if err := c.refreshDCOptionsRPC(context.Background(), tg.NewRPCClient(inv)); err != nil {
		t.Fatalf("refreshDCOptionsRPC: %v", err)
	}
	if got := spy.dcReads.Load(); got != 0 {
		t.Fatalf("storage.DCID() reads = %d, want 0", got)
	}
	dc3Candidates, err := c.dcOptionPool.CandidatesForDC(3, 0)
	if err != nil || len(dc3Candidates) != 1 || dc3Candidates[0].Address() != "149.154.175.101" {
		t.Fatalf("DC 3 candidates = %+v, err=%v; want [149.154.175.101]", dc3Candidates, err)
	}
	if dc4Candidates, err := c.dcOptionPool.CandidatesForDC(4, 0); err == nil && len(dc4Candidates) > 0 {
		t.Fatalf("DC 4 candidates leaked into pool: %+v", dc4Candidates)
	}
}

func TestServerAddrOverrideTakesPrecedenceAcrossPaths(t *testing.T) {
	const customAddr = "10.20.30.40:8443"

	base := NewMemoryStorage()
	_ = base.SetDCID(4)
	_ = base.SetAuthKey(bytes.Repeat([]byte{0x77}, 256))
	spy := &dcSpyStorage{MemoryStorage: base, dcReadErr: errors.New("must not read storage DCID")}

	c, err := NewClient(1, "hash", &Config{
		DC:               99,
		OverrideDC:       true,
		ServerAddr:       customAddr,
		ReconnectEnabled: true,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	// initSession succeeds for custom DC 99 because ServerAddr supplies the endpoint.
	sess, err := c.initSession(spy, nil)
	if err != nil {
		t.Fatalf("initSession(custom DC + ServerAddr): %v", err)
	}
	if sess.DC().ID != 99 || sess.DC().Address() != "10.20.30.40" || sess.DC().Port() != 8443 {
		t.Fatalf("session DC = %+v, want ID=99 10.20.30.40:8443", sess.DC())
	}

	// dialTransportContext dials ServerAddr directly and does not inject alternate IPv6 options.
	dialer := &recordingFailDialer{dialErr: errors.New("stop dial")}
	if _, err := c.dialTransportContext(context.Background(), sess.DC(), time.Second, dialer); err == nil {
		t.Fatal("dialTransportContext succeeded, want dial error")
	}
	dialed := dialer.dialed()
	if len(dialed) != 1 || dialed[0] != customAddr {
		t.Fatalf("dialed = %v, want [%s]", dialed, customAddr)
	}

	// refreshDCOptionsRPC does not merge help.getConfig options while ServerAddr is set.
	inv := newMockBotRPCInvoke()
	inv.setResult((&tg.HelpGetConfigRequest{}).ConstructorID(), &tg.Config{
		ThisDC: 99,
		DCOptions: []*tg.DCOption{
			{ID: 99, IpAddress: "149.154.175.101", Port: 443},
		},
	})
	if err := c.refreshDCOptionsRPC(context.Background(), tg.NewRPCClient(inv)); err != nil {
		t.Fatalf("refreshDCOptionsRPC: %v", err)
	}
	candidates, err := c.dcOptionPool.CandidatesForDC(99, 0)
	if err == nil {
		for _, cand := range candidates {
			if cand.Address() == "149.154.175.101" {
				t.Fatalf("help.getConfig endpoint merged into pool despite ServerAddr: %+v", candidates)
			}
		}
	}

	// reconnectOnce dials ServerAddr without reading Storage DC.
	c.storage = spy
	if err := c.state.SetConnecting(99); err != nil {
		t.Fatalf("SetConnecting: %v", err)
	}
	c.state.SetConnected()
	c.state.SetReconnecting(errors.New("drop"))
	reconnectDialer := &recordingFailDialer{dialErr: errors.New("stop reconnect")}
	c.setTestDialer(reconnectDialer)
	if err := c.reconnectOnce(); err == nil {
		t.Fatal("reconnectOnce succeeded, want dial error")
	}
	if got := reconnectDialer.dialed(); len(got) != 1 || got[0] != customAddr {
		t.Fatalf("reconnect dialed = %v, want [%s]", got, customAddr)
	}
	if got := spy.dcReads.Load(); got != 0 {
		t.Fatalf("storage.DCID() reads = %d, want 0", got)
	}

	// GetSession uses ServerAddr for custom DC IDs too.
	var gotFactoryAddr string
	var gotFactoryPort int
	c.setTestSessionFactory(func(_ context.Context, _ int, addr string, port int, _ []byte) (*session.Session, error) {
		gotFactoryAddr = addr
		gotFactoryPort = port
		return &session.Session{}, nil
	})
	if _, err := c.GetSession(context.Background(), 77, false, false); err != nil {
		t.Fatalf("GetSession(77): %v", err)
	}
	if gotFactoryAddr != "10.20.30.40" || gotFactoryPort != 8443 {
		t.Fatalf("GetSession factory got %s:%d, want 10.20.30.40:8443", gotFactoryAddr, gotFactoryPort)
	}
}

func TestServerAddrOverrideUsedByHTTPTransport(t *testing.T) {
	var hit atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api" {
			http.NotFound(w, r)
			return
		}
		hit.Store(true)
		_, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("pong"))
	}))
	defer srv.Close()

	addr := strings.TrimPrefix(srv.URL, "http://")
	c, err := NewClient(1, "hash", &Config{
		DC:            99,
		OverrideDC:    true,
		ServerAddr:    addr,
		HTTPTransport: &HTTPTransportConfig{TLS: false},
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	dc, err := c.resolveDataCenter(99)
	if err != nil {
		t.Fatalf("resolveDataCenter: %v", err)
	}
	st, err := c.dialTransportContext(context.Background(), dc, 5*time.Second, nil)
	if err != nil {
		t.Fatalf("dialTransportContext(HTTP): %v", err)
	}
	defer st.Close()

	if err := st.Send([]byte("ping")); err != nil {
		t.Fatalf("Send: %v", err)
	}
	reply, err := st.Recv()
	if err != nil {
		t.Fatalf("Recv: %v", err)
	}
	if !hit.Load() || string(reply) != "pong" {
		t.Fatalf("HTTP override hit=%v reply=%q, want true / %q", hit.Load(), string(reply), "pong")
	}
}

func TestOverrideDCMigrationUpdatesAndRollsBackDC(t *testing.T) {
	c, err := NewClient(12345, "hash", &Config{
		InMemory:   true,
		DC:         2,
		OverrideDC: true,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	st := NewMemoryStorage()
	_ = st.SetDCID(5) // deliberately different from Config.DC to verify override stays authoritative
	_ = st.SetAuthKey(bytes.Repeat([]byte{0x11}, 256))
	_ = st.SetUserID(42)
	_ = st.SetDate(1234)
	c.storage = st
	c.mainAuthKeyOrigin.Store(authKeyOriginLoaded)
	_ = c.state.SetConnecting(2)
	c.state.SetConnected()

	targetErr := errors.New("target unavailable")
	var attempts atomic.Int32
	err = c.switchPrimaryDC(context.Background(), 4, st, func(time.Duration) error {
		switch attempts.Add(1) {
		case 1:
			gotDC, dcErr := c.initialDCID(st)
			if dcErr != nil || gotDC != 4 {
				t.Fatalf("initialDCID during migration = %d, %v; want 4, nil", gotDC, dcErr)
			}
			return targetErr
		case 2:
			gotDC, dcErr := c.initialDCID(st)
			if dcErr != nil || gotDC != 2 {
				t.Fatalf("initialDCID during rollback = %d, %v; want 2, nil", gotDC, dcErr)
			}
			return nil
		default:
			t.Fatalf("unexpected connect attempt %d", attempts.Load())
			return nil
		}
	})
	if !errors.Is(err, targetErr) {
		t.Fatalf("switchPrimaryDC = %v, want %v", err, targetErr)
	}
	if c.DC() != 2 || !c.OverrideDC() {
		t.Fatalf("after rollback DC=%d OverrideDC=%v, want 2, true", c.DC(), c.OverrideDC())
	}
}

func TestOverrideDCEndToEndConnect(t *testing.T) {
	authKey := bytes.Repeat([]byte{0x5a}, 256)
	srv, err := newTestServer(authKey)
	if err != nil {
		t.Fatalf("newTestServer: %v", err)
	}
	defer srv.Close()

	base := NewMemoryStorage()
	if err := base.SetDCID(4); err != nil {
		t.Fatalf("SetDCID: %v", err)
	}
	if err := base.SetAuthKey(authKey); err != nil {
		t.Fatalf("SetAuthKey: %v", err)
	}
	if err := base.SetUserID(42); err != nil {
		t.Fatalf("SetUserID: %v", err)
	}
	spy := &dcSpyStorage{MemoryStorage: base, dcReadErr: errors.New("storage DC must be bypassed")}

	c, err := NewClient(1, "hash", &Config{
		DC:               3,
		OverrideDC:       true,
		ServerAddr:       srv.Addr(),
		Storage:          spy,
		TransportMode:    TransportModeIntermediate,
		NoUpdates:        true,
		ReconnectEnabled: false,
		HealthEnabled:    false,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	if err := c.Connect(5 * time.Second); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer c.Disconnect()

	if got := c.homeDC(); got != 3 {
		t.Fatalf("homeDC() = %d, want 3", got)
	}
	if got := c.Session().DC().ID; got != 3 {
		t.Fatalf("Session().DC().ID = %d, want 3", got)
	}
	if got := c.Health().CurrentDC; got != 3 {
		t.Fatalf("Health().CurrentDC = %d, want 3", got)
	}
	if got := spy.dcReads.Load(); got != 0 {
		t.Fatalf("storage.DCID() reads across Connect = %d, want 0", got)
	}
	if got := spy.dcWrites.Load(); got != 0 {
		t.Fatalf("storage.SetDCID() writes across Connect = %d, want 0", got)
	}
}
