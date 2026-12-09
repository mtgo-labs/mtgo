package telegram

import (
	"context"
	"testing"

	"github.com/mtgo-labs/mtgo/tg"
)

func TestGetWalletStakingInfo(t *testing.T) {
	c, inv := newClientWithMock(t)
	info := &tg.WalletStakingInfo{
		DepositsClosed: true,
		Apr:            0.114,
		Staked:         5_000_000_000,
		Available:      1_000_000_000,
		PendingTon:     500_000_000,
		RoundClosesAt:  1700000000,
	}
	inv.setResult(tg.WalletGetStakingInfoTypeID, info)

	got, err := c.GetWalletStakingInfo(context.Background())
	if err != nil {
		t.Fatalf("GetWalletStakingInfo() error: %v", err)
	}
	if got != info {
		t.Fatalf("GetWalletStakingInfo() = %#v, want the staking info", got)
	}
	if inv.callCount() != 1 {
		t.Errorf("RPC calls = %d, want 1", inv.callCount())
	}
}

func TestGetWalletStakeTransaction(t *testing.T) {
	c, inv := newClientWithMock(t)
	prepared := &tg.WalletStakingPrepared{Destination: "UQstake", Value: 2_000_000_000, Body: []byte("body")}
	inv.setResult(tg.WalletStakeTypeID, prepared)

	got, err := c.GetWalletStakeTransaction(context.Background(), 1_500_000_000, false)
	if err != nil {
		t.Fatalf("GetWalletStakeTransaction() error: %v", err)
	}
	if got != prepared {
		t.Fatalf("GetWalletStakeTransaction() = %#v, want the prepared transaction", got)
	}
	req, ok := inv.lastCall().(*tg.WalletStakeRequest)
	if !ok {
		t.Fatalf("expected WalletStakeRequest, got %T", inv.lastCall())
	}
	if req.StakeAll || req.Amount != 1_500_000_000 {
		t.Errorf("request = %#v, want a fixed stake amount", req)
	}

	if _, err := c.GetWalletStakeTransaction(context.Background(), 1_500_000_000, true); err != nil {
		t.Fatalf("GetWalletStakeTransaction(stakeAll) error: %v", err)
	}
	req, ok = inv.lastCall().(*tg.WalletStakeRequest)
	if !ok {
		t.Fatalf("expected WalletStakeRequest, got %T", inv.lastCall())
	}
	// stake-all reserves funds for a future withdrawal, so the amount is dropped.
	if !req.StakeAll || req.Amount != 0 {
		t.Errorf("request = %#v, want stake-all without an amount", req)
	}
}

func TestGetWalletUnstakeTransaction(t *testing.T) {
	c, inv := newClientWithMock(t)
	prepared := &tg.WalletStakingPrepared{Destination: "UQunstake", Value: 900_000_000, Body: []byte("body")}
	inv.setResult(tg.WalletUnstakeTypeID, prepared)

	got, err := c.GetWalletUnstakeTransaction(context.Background(), 900_000_000, false)
	if err != nil {
		t.Fatalf("GetWalletUnstakeTransaction() error: %v", err)
	}
	if got != prepared {
		t.Fatalf("GetWalletUnstakeTransaction() = %#v, want the prepared transaction", got)
	}
	req, ok := inv.lastCall().(*tg.WalletUnstakeRequest)
	if !ok {
		t.Fatalf("expected WalletUnstakeRequest, got %T", inv.lastCall())
	}
	if req.WithdrawAll || req.Amount != 900_000_000 {
		t.Errorf("request = %#v, want a fixed withdrawal amount", req)
	}

	if _, err := c.GetWalletUnstakeTransaction(context.Background(), 900_000_000, true); err != nil {
		t.Fatalf("GetWalletUnstakeTransaction(withdrawAll) error: %v", err)
	}
	req, ok = inv.lastCall().(*tg.WalletUnstakeRequest)
	if !ok {
		t.Fatalf("expected WalletUnstakeRequest, got %T", inv.lastCall())
	}
	if !req.WithdrawAll || req.Amount != 0 {
		t.Errorf("request = %#v, want withdraw-all without an amount", req)
	}
}
