package telegram

import (
	"testing"
	"time"

	"github.com/mtgo-labs/mtgo/tg"
)

func TestDedupCacheDuplicatePTSSkipped(t *testing.T) {
	d := newDedupCache()
	if !d.checkAndAdd(100) {
		t.Error("first checkAndAdd(100) = false, want true")
	}
	if d.checkAndAdd(100) {
		t.Error("second checkAndAdd(100) = true, want false (duplicate)")
	}
}

func TestDedupCacheDifferentPTSDispatched(t *testing.T) {
	d := newDedupCache()
	if !d.checkAndAdd(100) {
		t.Error("checkAndAdd(100) = false, want true")
	}
	if !d.checkAndAdd(200) {
		t.Error("checkAndAdd(200) = false, want true (different pts)")
	}
	if !d.checkAndAdd(300) {
		t.Error("checkAndAdd(300) = false, want true (different pts)")
	}
}

func TestDedupCacheZeroKeyAlwaysDispatched(t *testing.T) {
	d := newDedupCache()
	for i := range 5 {
		if !d.checkAndAdd(0) {
			t.Errorf("checkAndAdd(0) iteration %d = false, want true", i)
		}
	}
}

func TestDedupCacheTTLExpiry(t *testing.T) {
	d := newDedupCache()
	// Manually age the entry past the TTL.
	d.mu.Lock()
	d.seen[42] = time.Now().Add(-dedupTTL - time.Second)
	d.mu.Unlock()

	if !d.checkAndAdd(42) {
		t.Error("checkAndAdd(42) after TTL = false, want true (expired)")
	}
}

func TestDedupCacheBoundedCleanup(t *testing.T) {
	d := newDedupCache()
	for i := range dedupMaxEntries {
		d.checkAndAdd(int64(i + 1))
	}

	// Force all entries to expire, then trigger cleanup.
	now := time.Now()
	d.mu.Lock()
	for k := range d.seen {
		d.seen[k] = now.Add(-dedupTTL - time.Hour)
	}
	d.mu.Unlock()

	d.checkAndAdd(int64(dedupMaxEntries + 1))

	d.mu.Lock()
	got := len(d.seen)
	d.mu.Unlock()
	// Only the just-added entry should remain.
	if got > 2 {
		t.Errorf("after cleanup: len(seen) = %d, want <= 2", got)
	}
}

// TestUpdateDedupKeyAccountPTS verifies that account-scoped pts updates produce
// a key equal to the pts value.
func TestUpdateDedupKeyAccountPTS(t *testing.T) {
	upd := &tg.UpdateNewMessage{PTS: 100, PTSCount: 1}
	if key := updateDedupKey(upd); key != 100 {
		t.Errorf("account pts key = %d, want 100", key)
	}
}

// TestUpdateDedupKeyAccountQTS verifies that qts-bearing updates produce a
// distinct key that doesn't collide with pts keys.
func TestUpdateDedupKeyAccountQTS(t *testing.T) {
	upd := &tg.UpdateBotStopped{Stopped: true, Qts: 100}
	key := updateDedupKey(upd)
	if key == 0 {
		t.Fatal("qts key = 0, want non-zero")
	}
	// Must not collide with pts=100.
	if key == 100 {
		t.Errorf("qts key collides with account pts key")
	}
}

// TestUpdateDedupKeyChannelPTS verifies that channel-scoped updates compose
// channelID and pts into a distinct key.
func TestUpdateDedupKeyChannelPTS(t *testing.T) {
	upd := &tg.UpdateDeleteChannelMessages{
		ChannelID: 5,
		PTS:       100,
		PTSCount:  1,
	}
	key := updateDedupKey(upd)
	// Should be channelID<<32 | pts.
	want := int64(5)<<32 | 100
	if key != want {
		t.Errorf("channel pts key = %d, want %d", key, want)
	}
	// Must differ from account pts=100.
	if key == 100 {
		t.Error("channel pts key collides with account pts key")
	}
}

// TestUpdateDedupKeyNoSignature verifies that updates without pts/qts
// produce a zero key (always dispatched).
func TestUpdateDedupKeyNoSignature(t *testing.T) {
	upd := &tg.UpdateChannel{ChannelID: 5}
	if key := updateDedupKey(upd); key != 0 {
		t.Errorf("no-signature key = %d, want 0", key)
	}
}

// TestUpdateDedupKeyNil verifies nil input.
func TestUpdateDedupKeyNil(t *testing.T) {
	if key := updateDedupKey(nil); key != 0 {
		t.Errorf("nil key = %d, want 0", key)
	}
}

// TestUpdateDedupKeyDistinctChannels verifies that the same pts on different
// channels produces different keys.
func TestUpdateDedupKeyDistinctChannels(t *testing.T) {
	upd1 := &tg.UpdateDeleteChannelMessages{
		ChannelID: 1,
		Messages:  []int32{1},
		PTS:       50,
		PTSCount:  1,
	}
	upd2 := &tg.UpdateDeleteChannelMessages{
		ChannelID: 2,
		Messages:  []int32{2},
		PTS:       50,
		PTSCount:  1,
	}
	if updateDedupKey(upd1) == updateDedupKey(upd2) {
		t.Error("same pts on different channels produced same key")
	}
}

// TestDedupCacheNewMessageKnownByIdentity is the shape of issue #131: the
// push carries a message with its pts, a difference page returns it bare.
func TestDedupCacheNewMessageKnownByIdentity(t *testing.T) {
	msg := &tg.Message{ID: 200, PeerID: &tg.PeerChannel{ChannelID: 10}}
	push := &tg.UpdateNewChannelMessage{Message: msg, PTS: 5000, PTSCount: 1}
	recovered := &tg.UpdateNewChannelMessage{Message: msg}

	d := newDedupCache()
	if !d.checkAndAddNewMessage(push) {
		t.Fatal("pushed message = false, want true")
	}
	if d.checkAndAddNewMessage(recovered) {
		t.Error("recovered copy of a pushed message = true, want false")
	}

	// The two can also arrive the other way round.
	d = newDedupCache()
	if !d.checkAndAddNewMessage(recovered) {
		t.Fatal("recovered message = false, want true")
	}
	if d.checkAndAddNewMessage(push) {
		t.Error("pushed copy of a recovered message = true, want false")
	}
}

// TestDedupCacheNewMessageKeepsOthersNew checks that only a repeat of one
// message's arrival is held back.
func TestDedupCacheNewMessageKeepsOthersNew(t *testing.T) {
	d := newDedupCache()
	message := func(id int32, peer tg.PeerClass) *tg.UpdateNewMessage {
		return &tg.UpdateNewMessage{Message: &tg.Message{ID: id, PeerID: peer}}
	}
	user := &tg.PeerUser{UserID: 7}
	channel := &tg.PeerChannel{ChannelID: 7}
	if !d.checkAndAddNewMessage(message(1, user)) {
		t.Fatal("first message = false, want true")
	}
	for name, upd := range map[string]*tg.UpdateNewMessage{
		"next message of the peer": message(2, user),
		"same ID in a channel":     message(1, channel),
	} {
		if !d.checkAndAddNewMessage(upd) {
			t.Errorf("%s = false, want true", name)
		}
	}

	// Each edit is its own event, and edits keep their pts to be told apart.
	edit := &tg.UpdateEditMessage{Message: message(1, user).Message, PTS: 8, PTSCount: 1}
	for n := range 2 {
		if !d.checkAndAddNewMessage(edit) {
			t.Errorf("edit %d of a known message = false, want true", n+1)
		}
	}
	// A service message is a message's arrival too.
	service := &tg.UpdateNewChannelMessage{Message: &tg.MessageService{ID: 5, PeerID: channel}}
	if !d.checkAndAddNewMessage(service) {
		t.Error("first service message = false, want true")
	}
	if d.checkAndAddNewMessage(service) {
		t.Error("repeat of a service message = true, want false")
	}
	// Without a peer a message has no identity.
	empty := &tg.UpdateNewMessage{Message: &tg.MessageEmpty{ID: 1}}
	for n := range 2 {
		if !d.checkAndAddNewMessage(empty) {
			t.Errorf("message without a peer %d = false, want true", n+1)
		}
	}
	if !d.checkAndAddNewMessage(nil) {
		t.Error("nil update = false, want true")
	}
}

// TestDedupCacheNewMessageRemembersTheLatest checks the bound: once full, the
// newest message displaces the oldest and nothing else.
func TestDedupCacheNewMessageRemembersTheLatest(t *testing.T) {
	d := newDedupCache()
	message := func(id int32) *tg.UpdateNewChannelMessage {
		return &tg.UpdateNewChannelMessage{Message: &tg.Message{ID: id, PeerID: &tg.PeerChannel{ChannelID: 10}}}
	}
	full := int32(messageDedupCapacity)
	for id := int32(1); id <= full; id++ {
		if !d.checkAndAddNewMessage(message(id)) {
			t.Fatalf("message %d = false, want true", id)
		}
	}
	if !d.checkAndAddNewMessage(message(full + 1)) {
		t.Fatal("message beyond capacity = false, want true")
	}
	if !d.checkAndAddNewMessage(message(1)) {
		t.Error("oldest message still remembered once the set is full")
	}
	if d.checkAndAddNewMessage(message(3)) {
		t.Error("message 3 forgotten: only the oldest makes room")
	}
	if got := len(d.messages); got != messageDedupCapacity {
		t.Errorf("len(messages) = %d, want %d", got, messageDedupCapacity)
	}
}
