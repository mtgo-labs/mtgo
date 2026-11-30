package session

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mtgo-labs/mtgo/tg"
)

// newRotationTestPFS returns a temp key manager whose key is due for rotation
// (its validity window ends seconds from now, so the renewal margin already
// passed) or comfortably valid, as asked.
func newRotationTestPFS(due bool) *TempKeyManager {
	pfs := NewTempKeyManager(2, false, make([]byte, 256), true, nil, time.Now())
	issued := time.Now()
	if due {
		issued = issued.Add(-3590 * time.Second) // a 1h key with ~10s left
	}
	pfs.installGeneratedKey(&AuthResult{AuthKey: make([]byte, 256)}, 3600, issued)
	return pfs
}

// A due temp key with a rotation callback is rotated in place and the loop
// keeps running for the successor key; the session does not end.
func TestPFSRenewalRotatesInPlaceWithoutEndingTheSession(t *testing.T) {
	s := newSessionWithAuthKey(t)
	pfs := newRotationTestPFS(true)
	s.SetPFS(pfs)

	rotated := make(chan struct{}, 4)
	s.SetPFSRotation(func(context.Context) error {
		pfs.installGeneratedKey(&AuthResult{AuthKey: make([]byte, 256)}, 24*3600, time.Now())
		rotated <- struct{}{}
		return nil
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	loopDone := make(chan error, 1)
	go func() { loopDone <- s.pfsRenewalLoop(ctx) }()

	select {
	case <-rotated:
	case <-time.After(2 * time.Second):
		t.Fatal("the due temp key was not rotated")
	}
	select {
	case err := <-loopDone:
		t.Fatalf("pfsRenewalLoop returned after rotating: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
}

// A failing rotation ends the loop with the callback's error, which tears the
// session down the way an expiring key always has.
func TestPFSRenewalRotationFailureEndsTheLoop(t *testing.T) {
	s := newSessionWithAuthKey(t)
	s.SetPFS(newRotationTestPFS(true))
	wantErr := errors.New("dial failed")
	s.SetPFSRotation(func(context.Context) error { return wantErr })

	err := s.pfsRenewalLoop(context.Background())
	if !errors.Is(err, wantErr) {
		t.Fatalf("pfsRenewalLoop() = %v, want the rotation error", err)
	}
}

// Without a rotation callback the loop reports a due key, as it did before
// in-place rotation existed.
func TestPFSRenewalWithoutRotationCallbackKeepsLegacyBehavior(t *testing.T) {
	s := newSessionWithAuthKey(t)
	s.SetPFS(newRotationTestPFS(true))
	if err := s.pfsRenewalLoop(context.Background()); err == nil {
		t.Fatal("pfsRenewalLoop returned nil for a due key without a rotation callback")
	}
}

// makeFutureSaltsReply builds a server future_salts frame carrying one salt
// valid for the next hour.
func makeFutureSaltsReply(s *Session, salt int64) []byte {
	now := int32(time.Now().Unix())
	var salts, body bytes.Buffer
	if err := (&tg.FutureSalt{ValidSince: now - 60, ValidUntil: now + 3600, Salt: salt}).Encode(&salts); err != nil {
		panic(err)
	}
	tg.WriteInt(&body, tg.FutureSaltsTypeID)
	tg.WriteLong(&body, 0) // req_msg_id: not matched on the receive path
	tg.WriteInt(&body, uint32(now))
	tg.WriteInt(&body, tg.VectorTypeID)
	tg.WriteInt(&body, 1)
	body.Write(salts.Bytes())
	return makeEncryptedRawResponse(s, makeServerMsgID(), 0, body.Bytes())
}

// The rebind runs while it holds the write lock exclusively. Its own Invoke
// needs a salt refresh when the current salt has expired, and that refresh
// travels through writeEncryptedDirect — which used to honor the pause lock
// and wait for the rebind holding it. The recovery deadlocked on itself.
func TestPFSRecoverySaltRefreshDoesNotDeadlockOnItsOwnWriteLock(t *testing.T) {
	s, mt, pfs, cleanup := newPFSRecoveryTestSession(t)
	defer cleanup()
	s.SetPFSInitConnection(func(context.Context) error { return nil })

	// Expire the salt: the first thing the recovery's bind query does is
	// refresh it.
	s.saltMgr.StoreFromFutureSalts([]saltEntry{{
		validSince: time.Now().Unix() - 120,
		validUntil: time.Now().Unix() - 60,
		salt:       1,
	}})

	recoveryDone := make(chan error, 1)
	go func() {
		recoveryDone <- s.recoverPFSBinding(context.Background(), pfs, pfs.BindEpoch())
	}()

	_, constructor := nextOutgoingConstructor(t, s, mt)
	if constructor != tg.GetFutureSaltsTypeID {
		t.Fatalf("recovery's first frame = 0x%x, want the salt refresh", constructor)
	}
	mt.recvCh <- makeFutureSaltsReply(s, 4242)

	for deadline := time.Now().Add(2 * time.Second); s.saltMgr.IsExpired(); {
		if time.Now().After(deadline) {
			t.Fatal("the salt refresh was not applied")
		}
		time.Sleep(time.Millisecond)
	}

	bindMsgID, constructor := nextOutgoingConstructor(t, s, mt)
	if constructor != tg.AuthBindTempAuthKeyTypeID {
		t.Fatalf("after the salt refresh the recovery sent 0x%x, want auth.bindTempAuthKey", constructor)
	}
	mt.recvCh <- makeEncryptedResponse(s, makeServerMsgID(), uint32(s.msgFactory.AllocateSeqNo(false)), &tg.RPCResult{
		ReqMsgID: bindMsgID,
		Result:   &tg.BoolTrue{},
	})

	select {
	case err := <-recoveryDone:
		if err != nil {
			t.Fatalf("recoverPFSBinding: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the recovery deadlocked on its own salt refresh")
	}
	if got := s.saltMgr.Load(); got != 4242 {
		t.Errorf("salt = %d, want the refreshed 4242", got)
	}
}
