package session

import (
	"bytes"
	"testing"
	"time"

	"github.com/mtgo-labs/mtgo/tg"
)

// fixedClock always reports the same instant.
type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

// Salt validity windows are stamped in server time. When the host clock is
// off, the session learns the offset; the salt manager must then compare
// windows with the corrected time. Reading the raw clock made a salt with an
// hour of life left look expired, so every send stalled on a refresh.
func TestSaltWindowsUseServerAdjustedTime(t *testing.T) {
	serverNow := time.Unix(1_700_000_000, 0)
	for _, skew := range []time.Duration{3 * time.Hour, -3 * time.Hour, 90 * time.Second} {
		s := newSessionWithAuthKey(t)
		s.SetClock(fixedClock{serverNow.Add(skew)})
		s.SetServerTime(serverNow)

		s.saltMgr.StoreFromFutureSalts([]saltEntry{
			{validSince: serverNow.Unix() - 60, validUntil: serverNow.Unix() + 3540, salt: 111},
			{validSince: serverNow.Unix() + 3540, validUntil: serverNow.Unix() + 7140, salt: 222},
		})
		if s.saltMgr.IsExpired() {
			t.Errorf("host clock off by %v: a salt valid for another 59 minutes reads as expired", skew)
		}
		if got := s.saltMgr.Load(); got != 111 {
			t.Errorf("host clock off by %v: current salt = %d, want 111", skew, got)
		}
		if refresh := s.saltMgr.NextRefreshIn(); refresh <= 0 || refresh > time.Hour {
			t.Errorf("host clock off by %v: next salt refresh in %v, want within the hour", skew, refresh)
		}
		if want := serverNow.Unix(); s.Now().Unix() != want {
			t.Errorf("Now() = %d, want the server time %d", s.Now().Unix(), want)
		}
	}
}

// The raw clock stays the reference when no offset has been learned.
func TestSaltWindowsWithoutOffsetUseTheClock(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	s := newSessionWithAuthKey(t)
	s.SetClock(fixedClock{now})
	s.saltMgr.StoreFromFutureSalts([]saltEntry{
		{validSince: now.Unix() - 60, validUntil: now.Unix() + 600, salt: 7},
	})
	if s.saltMgr.IsExpired() {
		t.Fatal("a salt valid for another 10 minutes reads as expired")
	}
	// Learning that the server is an hour ahead retires it at once.
	s.SetServerTime(now.Add(time.Hour))
	if !s.saltMgr.IsExpired() {
		t.Fatal("a salt that expired an hour ago in server time still reads as valid")
	}
}

// The temporary-key handshake must run on the client's configured clock and
// trust root, exactly like the permanent-key one.
func TestTempKeyManagerGenerateUsesConfiguredClockAndKeySet(t *testing.T) {
	server := newMockAuthServer(t, nil)
	handshakeTime := time.Unix(1_500_000_000, 0)
	keySet, seal := server.trust()

	mgr := NewTempKeyManager(2, false, makeAuthKey(), true, nil)
	mgr.SetClock(fixedClock{handshakeTime})
	mgr.SetKeySet(keySet)
	mgr.rsaEncrypt = seal

	if err := mgr.Generate(server); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if err := server.checkViolations(); err != nil {
		t.Fatalf("the client broke the protocol: %v", err)
	}
	if len(server.clientMsgIDs) == 0 {
		t.Fatal("the mock saw no handshake frames")
	}
	if got := server.clientMsgIDs[0] >> 32; got != handshakeTime.Unix() {
		t.Errorf("first handshake frame is stamped %d, want the configured clock's %d", got, handshakeTime.Unix())
	}
	inner, ok := server.innerData.(*tg.PQInnerDataTempDC)
	if !ok {
		t.Fatalf("client sent %T, want *tg.PQInnerDataTempDC", server.innerData)
	}
	if inner.ExpiresIn != 24*60*60 || inner.DC != 2 {
		t.Errorf("temp key requested with expires_in = %d, dc = %d; want 86400, 2", inner.ExpiresIn, inner.DC)
	}
	key, _ := mgr.GetKey()
	if !bytes.Equal(key, server.keys[0]) {
		t.Error("temporary key differs from the one the server derived")
	}
}

// Without SetClock the handshake frames carry the system clock's time. The
// trust root is still set here, since the mock's key is not one of the
// bundled Telegram keys.
func TestTempKeyManagerGenerateWithoutClockUsesSystemClock(t *testing.T) {
	server := newMockAuthServer(t, nil)
	keySet, seal := server.trust()
	mgr := NewTempKeyManager(2, false, makeAuthKey(), true, nil)
	mgr.SetKeySet(keySet)
	mgr.rsaEncrypt = seal
	if err := mgr.Generate(server); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	stamp := server.clientMsgIDs[0] >> 32
	if d := time.Since(time.Unix(stamp, 0)); d < -time.Minute || d > time.Minute {
		t.Errorf("handshake frame is stamped %d, %v away from the system clock", stamp, d.Truncate(time.Second))
	}
}
