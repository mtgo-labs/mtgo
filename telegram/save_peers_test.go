package telegram

import (
	"testing"

	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// SavePeers defaults to true, but an explicit false in a caller config must
// survive the merge instead of being replaced by that default (issue #111).
func TestSavePeersFalseSurvivesMerge(t *testing.T) {
	derived := DefaultConfig
	derived.SavePeers = false

	tests := []struct {
		name string
		cfg  *Config
		want bool
	}{
		{name: "nil config keeps the default", cfg: nil, want: true},
		{name: "explicit true", cfg: &Config{SavePeers: true}, want: true},
		{name: "explicit false", cfg: &Config{SessionName: "t", SavePeers: false}, want: false},
		{name: "omitted from a passed config", cfg: &Config{SessionName: "t"}, want: false},
		{name: "DefaultConfig with the field flipped", cfg: &derived, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := NewClient(1, "hash", tt.cfg)
			if err != nil {
				t.Fatalf("NewClient: %v", err)
			}
			if got := c.config().SavePeers; got != tt.want {
				t.Fatalf("SavePeers = %v, want %v", got, tt.want)
			}
		})
	}
}

// With SavePeers off the peers table must stay empty however peers arrive:
// through the manager's ingest funnel and through the username write in
// toUpdate, which bypasses that funnel.
func TestSavePeersOffKeepsPeerStoreEmpty(t *testing.T) {
	const wantSaved = 3 // ingested user, ingested channel, UpdateUserName row

	for _, save := range []bool{false, true} {
		name := "off"
		if save {
			name = "on"
		}
		t.Run(name, func(t *testing.T) {
			c, err := NewClient(1, "hash", &Config{InMemory: true, SessionName: "test", SavePeers: save, NoUpdates: true})
			if err != nil {
				t.Fatalf("NewClient: %v", err)
			}
			st := NewMemoryStorage()
			c.storage = st

			c.peersManager().Ingest(
				[]tg.UserClass{&tg.User{ID: 10, AccessHash: 100, Username: "alice"}},
				[]tg.ChatClass{&tg.Channel{ID: 11, AccessHash: 101, Title: "chan"}},
			)
			c.toUpdate(
				&tg.UpdateUserName{UserID: 20, FirstName: "Bob", Usernames: []*tg.Username{{Username: "bob"}}},
				map[int64]*types.User{},
				map[int64]*types.Chat{},
				types.NewPeerMapFromClasses(nil, nil),
			)

			stored, err := st.LoadPeers()
			if err != nil {
				t.Fatalf("LoadPeers: %v", err)
			}
			want := 0
			if save {
				want = wantSaved
			}
			if len(stored) != want {
				t.Fatalf("SavePeers=%v: %d peer rows persisted, want %d: %+v", save, len(stored), want, stored)
			}

			// The in-memory cache is populated regardless.
			if peer, err := c.peersManager().Cached(10); err != nil || peer == nil {
				t.Fatalf("Cached(10) = %v, %v; want the ingested user in memory", peer, err)
			}
		})
	}
}
