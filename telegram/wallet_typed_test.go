package telegram

import (
	"slices"
	"testing"

	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

func TestWalletTypedMethods(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})

	// A wallet that is still being created is a state, not a missing one.
	inv.setResult(tg.WalletGetStateTypeID, &tg.WalletStateEmpty{Creating: true})
	state, err := c.GetWalletStateTyped(t.Context())
	if err != nil {
		t.Fatalf("GetWalletStateTyped: %v", err)
	}
	if state == nil || !state.IsBeingCreated || state.WalletAddress != "" {
		t.Fatalf("state = %+v, want a wallet being created", state)
	}
	inv.setResult(tg.WalletGetStateTypeID, &tg.WalletState{
		Address: "0:1", PublicKey: []byte("pk"), Balance: 5, BackupEnabled: true, CanExportPhrase: true,
	})
	state, err = c.GetWalletStateTyped(t.Context())
	if err != nil {
		t.Fatalf("GetWalletStateTyped: %v", err)
	}
	if state.WalletAddress != "0:1" || state.GramAmount != 5 || !state.IsBackupEnabled || !state.CanExportPhrase || state.IsBeingCreated {
		t.Fatalf("state = %+v", state)
	}

	inv.setResult(tg.WalletGetUserAddressesTypeID, &tg.WalletUserAddresses{
		Addresses: []*tg.WalletUserAddress{{UserID: 10, Address: "0:a", PublicKey: []byte("pk")}},
		Users:     []tg.UserClass{&tg.User{ID: 10, FirstName: "Ann"}},
	})
	addresses, err := c.GetWalletUserAddressesTyped(t.Context(), []int64{10}, nil, true)
	if err != nil {
		t.Fatalf("GetWalletUserAddressesTyped: %v", err)
	}
	// The raw method answers with the addresses alone; the typed one adds
	// the owner the response names.
	if len(addresses) != 1 || addresses[0].WalletAddress != "0:a" || addresses[0].User == nil || addresses[0].User.ID != 10 {
		t.Fatalf("addresses = %+v", addresses)
	}
	req, ok := inv.lastCall().(*tg.WalletGetUserAddressesRequest)
	if !ok || !req.Force || len(req.ID) != 1 || len(req.Addresses) != 0 {
		t.Fatalf("request = %#v, want the forced lookup of user 10", inv.lastCall())
	}

	wallet, err := c.GetWalletAddress(t.Context(), "0:a")
	if err != nil {
		t.Fatalf("GetWalletAddress: %v", err)
	}
	if wallet == nil || wallet.WalletAddress != "0:a" || wallet.User == nil {
		t.Fatalf("wallet = %+v", wallet)
	}
	req, ok = inv.lastCall().(*tg.WalletGetUserAddressesRequest)
	if !ok || req.Force || len(req.ID) != 0 || !slices.Equal(req.Addresses, []string{"0:a"}) {
		t.Fatalf("request = %#v, want the lookup of the address", inv.lastCall())
	}

	wallet, err = c.CreateWallet(t.Context(), 10)
	if err != nil {
		t.Fatalf("CreateWallet: %v", err)
	}
	if wallet == nil || wallet.WalletAddress != "0:a" {
		t.Fatalf("created wallet = %+v", wallet)
	}
	req, ok = inv.lastCall().(*tg.WalletGetUserAddressesRequest)
	if !ok || !req.Force || len(req.ID) != 1 {
		t.Fatalf("request = %#v, want the forced lookup creating the wallet", inv.lastCall())
	}

	inv.setResult(tg.WalletReplaceWalletTypeID, &tg.WalletState{Address: "0:new", Balance: 0})
	state, err = c.DeleteWallet(t.Context(), "")
	if err != nil {
		t.Fatalf("DeleteWallet: %v", err)
	}
	if state == nil || state.WalletAddress != "0:new" {
		t.Fatalf("state = %+v", state)
	}
	replaced, ok := inv.lastCall().(*tg.WalletReplaceWalletRequest)
	if !ok || replaced.Password != nil {
		t.Fatalf("request = %#v, want a replacement without a password", inv.lastCall())
	}
	if _, ok := replaced.Wallet.(*tg.InputWalletNew); !ok {
		t.Fatalf("replacement = %#v, want a new empty wallet", replaced.Wallet)
	}

	inv.setResult(tg.WalletGetProofChallengeTypeID, &tg.WalletProofChallenge{Payload: "sign me", Domain: "example.com", Expires: 1700000000})
	challenge, err := c.GetProofChallengeTyped(t.Context())
	if err != nil || challenge == nil || challenge.Payload != "sign me" || challenge.Domain != "example.com" || challenge.Expires.Unix() != 1700000000 {
		t.Fatalf("challenge = %+v, %v", challenge, err)
	}

	inv.setResult(tg.WalletGetStakingInfoTypeID, &tg.WalletStakingInfo{Halted: true, Apr: 0.05, Staked: 1, Available: 2, PendingTon: 3, RoundClosesAt: 1700000000})
	info, err := c.GetWalletStakingInfoTyped(t.Context())
	if err != nil || info == nil || !info.IsHalted || info.AnnualRate != 0.05 || info.StakedAmount != 1 || info.AvailableAmount != 2 ||
		info.PendingAmount != 3 || info.RoundCloseDate.Unix() != 1700000000 {
		t.Fatalf("staking info = %+v, %v", info, err)
	}

	inv.setResult(tg.WalletStakeTypeID, &tg.WalletStakingPrepared{Destination: "0:stake", Value: 7, Body: []byte("body")})
	stake, err := c.GetWalletStakeTransactionTyped(t.Context(), 7, false)
	if err != nil || stake == nil || stake.DestinationAddress != "0:stake" || stake.GramAmount != 7 || string(stake.Body) != "body" {
		t.Fatalf("stake transaction = %+v, %v", stake, err)
	}

	inv.setResult(tg.WalletUnstakeTypeID, &tg.WalletStakingPrepared{Destination: "0:wallet", Value: 8, Body: []byte("out")})
	unstake, err := c.GetWalletUnstakeTransactionTyped(t.Context(), 8, false)
	if err != nil || unstake == nil || unstake.DestinationAddress != "0:wallet" || unstake.GramAmount != 8 {
		t.Fatalf("unstake transaction = %+v, %v", unstake, err)
	}
}

func TestWalletTypedMethodsFailures(t *testing.T) {
	c, inv := newClientWithMock(t)

	// An unknown peer is reported, not silently answered.
	if _, err := c.GetWalletUserAddressesTyped(t.Context(), []int64{99}, nil, false); err == nil {
		t.Fatal("GetWalletUserAddressesTyped: want an error for a user that cannot be resolved")
	}
	// Resolving the user may have asked the server; the listing itself did not start.
	for i := 0; i < inv.callCount(); i++ {
		if _, ok := inv.callAt(t, i).(*tg.WalletGetUserAddressesRequest); ok {
			t.Fatalf("call %d is a wallet address lookup: it must not start with a user left unresolved", i)
		}
	}

	// An empty answer leaves the convenience methods without a wallet.
	inv.setResult(tg.WalletGetUserAddressesTypeID, &tg.WalletUserAddresses{})
	if wallet, err := c.GetWalletAddress(t.Context(), "0:none"); err != nil || wallet != nil {
		t.Fatalf("wallet = %+v, %v, want none", wallet, err)
	}
}

func TestGetChatShareThemeBackdropsTyped(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResult(tg.MessagesGetShareThemeBackdropsTypeID, &tg.ShareThemeBackdrops{
		Backdrops: []*tg.ShareThemeBackdropOption{{
			BackdropID: 1, Name: "Blue", CenterColor: 1, EdgeColor: 2, PatternColor: 3, TextColor: 4,
		}},
	})

	backdrops, err := c.GetChatShareThemeBackdropsTyped(t.Context())
	if err != nil {
		t.Fatalf("GetChatShareThemeBackdropsTyped: %v", err)
	}
	if len(backdrops) != 1 {
		t.Fatalf("backdrops = %+v", backdrops)
	}
	if got := backdrops[0]; got.ID != 1 || got.Name != "Blue" || got.Colors != (types.UniqueGiftBackdropColors{CenterColor: 1, EdgeColor: 2, SymbolColor: 3, TextColor: 4}) {
		t.Fatalf("backdrop = %+v", got)
	}
	// The raw method is still answered with the raw options.
	options, err := c.GetChatShareThemeBackdrops(t.Context())
	if err != nil || len(options) != 1 || options[0].Name != "Blue" {
		t.Fatalf("options = %+v, %v", options, err)
	}
}
