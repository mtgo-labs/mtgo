package types

import (
	"testing"
	"time"

	"github.com/mtgo-labs/mtgo/tg"
)

func TestParseUserTonWalletAddress(t *testing.T) {
	pm := NewPeerMapFromClasses([]tg.UserClass{&tg.User{ID: 10, FirstName: "Ada"}}, nil)
	address := ParseUserTonWalletAddress(&tg.WalletUserAddress{
		UserID: 10, Address: "EQabc", PublicKey: []byte("pk"),
	}, pm)
	if address == nil || address.WalletAddress != "EQabc" || string(address.PublicKey) != "pk" || address.User == nil || address.User.ID != 10 {
		t.Fatalf("address = %+v", address)
	}
	// An owner the page did not carry stays unset.
	address = ParseUserTonWalletAddress(&tg.WalletUserAddress{UserID: 11, Address: "EQx"}, pm)
	if address == nil || address.User != nil || address.WalletAddress != "EQx" {
		t.Fatalf("address = %+v", address)
	}
	if ParseUserTonWalletAddress(nil, pm) != nil {
		t.Fatal("a nil address must parse as nil")
	}
	if address := ParseUserTonWalletAddress(&tg.WalletUserAddress{Address: "EQy"}, nil); address == nil || address.User != nil {
		t.Fatalf("address without a peer map = %+v", address)
	}
}

func TestParseTonWalletState(t *testing.T) {
	state := ParseTonWalletState(&tg.WalletState{
		Address: "EQabc", PublicKey: []byte("pk"), Balance: 5_000_000_000,
		BackupEnabled: true, CanEnableBackup: true, CanExportPhrase: true,
	})
	if state == nil || state.WalletAddress != "EQabc" || state.GramAmount != 5_000_000_000 || state.IsBeingCreated ||
		!state.IsBackupEnabled || !state.CanEnableBackup || !state.CanExportPhrase {
		t.Fatalf("state = %+v", state)
	}
	// A wallet under creation carries nothing but that fact.
	state = ParseTonWalletState(&tg.WalletStateEmpty{Creating: true})
	if state == nil || !state.IsBeingCreated || state.WalletAddress != "" || state.GramAmount != 0 || state.IsBackupEnabled {
		t.Fatalf("state under creation = %+v", state)
	}
	if ParseTonWalletState(nil) != nil {
		t.Fatal("a nil state must parse as nil")
	}
}

func TestParseTonWalletStakingInfoAndTransaction(t *testing.T) {
	info := ParseTonWalletStakingInfo(&tg.WalletStakingInfo{
		Halted: true, DepositsClosed: true, Apr: 4.5, Staked: 10, Available: 20, PendingTon: 30, RoundClosesAt: 1700000000,
	})
	if info == nil || !info.IsHalted || !info.AreDepositsClosed || info.AnnualRate != 4.5 || info.StakedAmount != 10 ||
		info.AvailableAmount != 20 || info.PendingAmount != 30 || !info.RoundCloseDate.Equal(time.Unix(1700000000, 0)) {
		t.Fatalf("info = %+v", info)
	}
	tx := ParseTonWalletStakingTransaction(&tg.WalletStakingPrepared{Destination: "EQstake", Value: 2_000_000_000, Body: []byte("body")})
	if tx == nil || tx.DestinationAddress != "EQstake" || tx.GramAmount != 2_000_000_000 || string(tx.Body) != "body" {
		t.Fatalf("transaction = %+v", tx)
	}
	if ParseTonWalletStakingInfo(nil) != nil || ParseTonWalletStakingTransaction(nil) != nil {
		t.Fatal("nil inputs must parse as nil")
	}
}

func TestParseTonWalletOwnershipProofChallenge(t *testing.T) {
	challenge := ParseTonWalletOwnershipProofChallenge(&tg.WalletProofChallenge{Payload: "pay", Expires: 1700000000, Domain: "t.me"})
	if challenge == nil || challenge.Payload != "pay" || !challenge.Expires.Equal(time.Unix(1700000000, 0)) || challenge.Domain != "t.me" {
		t.Fatalf("challenge = %+v", challenge)
	}
	if ParseTonWalletOwnershipProofChallenge(nil) != nil {
		t.Fatal("a nil challenge must parse as nil")
	}
}
