package telegram

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mtgo-labs/mtgo/internal/peerid"
	"github.com/mtgo-labs/mtgo/telegram/types"

	"github.com/mtgo-labs/mtgo/tg"
)

// shortSentUpdate returns an UpdateShortSentMessage whose fields are all
// distinguishable, so tests can verify each one is carried into the message.
func shortSentUpdate() *tg.UpdateShortSentMessage {
	return &tg.UpdateShortSentMessage{
		ID:        99,
		Date:      1700000000,
		Out:       true,
		Media:     &tg.MessageMediaGeo{Geo: &tg.GeoPoint{Long: 1.5, Lat: 2.5}},
		Entities:  []tg.MessageEntityClass{&tg.MessageEntityBold{Offset: 0, Length: 4}},
		TTLPeriod: 60,
	}
}

// requireBoundMessage asserts msg carries the short-sent fields into a parsed
// message and that a binder is attached (a bound call must not report
// ErrNoBinder).
func requireBoundMessage(t *testing.T, msg *types.Message, wantID int32, wantDate time.Time) {
	t.Helper()
	if msg == nil {
		t.Fatal("extractSingleMessage() = nil, want a message")
	}
	if msg.ID != wantID {
		t.Errorf("ID = %d, want %d", msg.ID, wantID)
	}
	if !msg.Out {
		t.Error("Out = false, want true")
	}
	if !msg.Date.Equal(wantDate) {
		t.Errorf("Date = %v, want %v", msg.Date, wantDate)
	}
	loc, ok := msg.Media.(*types.LocationMedia)
	if !ok {
		t.Errorf("Media = %T, want *types.LocationMedia", msg.Media)
	} else if loc.Latitude != 2.5 || loc.Longitude != 1.5 {
		t.Errorf("Media = %v, want lat 2.5 long 1.5", loc)
	}
	if len(msg.Entities) != 1 {
		t.Errorf("len(Entities) = %d, want 1", len(msg.Entities))
	}
	if _, err := msg.EditContext(context.Background(), "edited"); errors.Is(err, types.ErrNoBinder) {
		t.Error("binder not attached to extracted message")
	}
}

func TestExtractSingleMessageShortSentPeerVariants(t *testing.T) {
	c, _ := newClientWithMock(t)
	c.me = &types.User{ID: 42}

	tests := []struct {
		name       string
		peer       tg.InputPeerClass
		wantChatID int64
		wantPeer   tg.PeerClass
	}{
		{"user", &tg.InputPeerUser{UserID: 111}, 111, &tg.PeerUser{UserID: 111}},
		{"user from message", &tg.InputPeerUserFromMessage{UserID: 112, MsgID: 5}, 112, &tg.PeerUser{UserID: 112}},
		{"chat", &tg.InputPeerChat{ChatID: 555}, peerid.MarkChat(555), &tg.PeerChat{ChatID: 555}},
		{"channel", &tg.InputPeerChannel{ChannelID: 777}, peerid.MarkChannel(777), &tg.PeerChannel{ChannelID: 777}},
		{"channel from message", &tg.InputPeerChannelFromMessage{ChannelID: 778, MsgID: 6}, peerid.MarkChannel(778), &tg.PeerChannel{ChannelID: 778}},
		{"self", &tg.InputPeerSelf{}, 42, &tg.PeerUser{UserID: 42}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg, err := extractSingleMessage(shortSentUpdate(), c, tt.peer)
			if err != nil {
				t.Fatalf("extractSingleMessage(%T) error: %v", tt.peer, err)
			}
			requireBoundMessage(t, msg, 99, time.Unix(1700000000, 0))
			if msg.ChatID != tt.wantChatID {
				t.Errorf("ChatID = %d, want %d", msg.ChatID, tt.wantChatID)
			}
			raw, ok := msg.Raw.(*tg.Message)
			if !ok {
				t.Fatalf("Raw = %T, want *tg.Message", msg.Raw)
			}
			if !reflect.DeepEqual(raw.PeerID, tt.wantPeer) {
				t.Errorf("PeerID = %#v, want %#v", raw.PeerID, tt.wantPeer)
			}
		})
	}
}

func TestExtractSingleMessageShortSentNilPeer(t *testing.T) {
	c, _ := newClientWithMock(t)

	// Callers without a destination peer (gift/payment RPCs) must keep
	// receiving a message rather than an error on a short response.
	msg, err := extractSingleMessage(shortSentUpdate(), c, nil)
	if err != nil {
		t.Fatalf("extractSingleMessage(nil peer) error: %v", err)
	}
	requireBoundMessage(t, msg, 99, time.Unix(1700000000, 0))
	if msg.ChatID != 0 {
		t.Errorf("ChatID = %d, want 0", msg.ChatID)
	}
}

func TestExtractSingleMessageShortSentBinderInvokesClient(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(111, &tg.InputPeerUser{UserID: 111, AccessHash: 1})

	msg, err := extractSingleMessage(shortSentUpdate(), c, &tg.InputPeerUser{UserID: 111})
	if err != nil {
		t.Fatalf("extractSingleMessage() error: %v", err)
	}

	// A bound convenience method must reach the client, unlike an unbound one.
	if _, err := (&types.Message{ID: 99, ChatID: 111}).EditContext(context.Background(), "edited"); !errors.Is(err, types.ErrNoBinder) {
		t.Fatalf("unbound message error = %v, want ErrNoBinder", err)
	}
	edited, err := msg.EditContext(context.Background(), "edited")
	if err != nil {
		t.Fatalf("EditContext() error: %v", err)
	}
	if edited == nil {
		t.Fatal("EditContext() = nil, want a message")
	}
	if inv.callCount() != 1 {
		t.Errorf("RPC calls = %d, want 1", inv.callCount())
	}
}

func TestExtractSingleMessageShortSentSelfWithoutMe(t *testing.T) {
	tests := []struct {
		name   string
		client func(t *testing.T) *Client
	}{
		{"disconnected client", func(t *testing.T) *Client {
			t.Helper()
			return &Client{state: newConnectionState()}
		}},
		{"connected client without cached user", func(t *testing.T) *Client {
			t.Helper()
			// The mock answers UsersGetFullUser with an unusable type, so
			// Me()'s refresh fails and returns nil.
			c, _ := newClientWithMock(t)
			return c
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := tt.client(t)
			msg, err := extractSingleMessage(shortSentUpdate(), c, &tg.InputPeerSelf{})
			if err == nil {
				t.Fatal("extractSingleMessage(InputPeerSelf) error = nil, want an error")
			}
			if !strings.Contains(err.Error(), "authenticated user unavailable") {
				t.Errorf("error = %v, want it to mention the unavailable user", err)
			}
			if msg != nil {
				t.Errorf("extractSingleMessage() = %#v, want nil message", msg)
			}
		})
	}
}

func TestExtractSingleMessageShortSentUnknownPeer(t *testing.T) {
	c, _ := newClientWithMock(t)

	msg, err := extractSingleMessage(shortSentUpdate(), c, &tg.InputPeerEmpty{})
	if err == nil {
		t.Fatal("extractSingleMessage(InputPeerEmpty) error = nil, want an error")
	}
	if !strings.Contains(err.Error(), "no destination peer") {
		t.Errorf("error = %v, want it to mention the missing destination peer", err)
	}
	if msg != nil {
		t.Errorf("extractSingleMessage() = %#v, want nil message", msg)
	}
}

func TestExtractSingleMessageUpdatesParsesNewMessage(t *testing.T) {
	c, _ := newClientWithMock(t)

	upd := &tg.Updates{
		Updates: []tg.UpdateClass{
			&tg.UpdateNewMessage{
				Message: &tg.Message{
					ID:      7,
					Date:    1700000000,
					PeerID:  &tg.PeerUser{UserID: 111},
					Message: "hello",
				},
			},
		},
	}

	msg, err := extractSingleMessage(upd, c, nil)
	if err != nil {
		t.Fatalf("extractSingleMessage() error: %v", err)
	}
	if msg == nil || msg.ID != 7 || msg.Text != "hello" || msg.ChatID != 111 {
		t.Fatalf("extractSingleMessage() = %#v, want message 7 to user 111", msg)
	}
	if _, err := msg.EditContext(context.Background(), "edited"); errors.Is(err, types.ErrNoBinder) {
		t.Error("binder not attached to extracted message")
	}
}

func TestExtractSingleMessageUpdatesWithoutMessage(t *testing.T) {
	c, _ := newClientWithMock(t)

	if _, err := extractSingleMessage(&tg.Updates{}, c, nil); !errors.Is(err, ErrNoMessageUpdates) {
		t.Errorf("error = %v, want ErrNoMessageUpdates", err)
	}
}

func TestExtractSingleMessageShortParsesEditMessage(t *testing.T) {
	c, _ := newClientWithMock(t)

	upd := &tg.UpdateShort{
		Update: &tg.UpdateEditMessage{
			Message: &tg.Message{
				ID:      8,
				Date:    1700000000,
				PeerID:  &tg.PeerChat{ChatID: 555},
				Message: "edited",
			},
		},
	}

	msg, err := extractSingleMessage(upd, c, nil)
	if err != nil {
		t.Fatalf("extractSingleMessage() error: %v", err)
	}
	if msg == nil || msg.ID != 8 || msg.Text != "edited" || msg.ChatID != peerid.MarkChat(555) {
		t.Fatalf("extractSingleMessage() = %#v, want message 8 in chat -555", msg)
	}
}

func TestExtractSingleMessageShortWithoutMessage(t *testing.T) {
	c, _ := newClientWithMock(t)

	upd := &tg.UpdateShort{Update: &tg.UpdateUserStatus{}}
	if _, err := extractSingleMessage(upd, c, nil); !errors.Is(err, ErrNoMessageShort) {
		t.Errorf("error = %v, want ErrNoMessageShort", err)
	}
}

func TestExtractSingleMessageUnexpectedUpdates(t *testing.T) {
	c, _ := newClientWithMock(t)

	_, err := extractSingleMessage(&tg.UpdatesTooLong{}, c, nil)
	if err == nil || !strings.Contains(err.Error(), "unexpected updates type") {
		t.Errorf("error = %v, want it to mention the unexpected updates type", err)
	}
}
