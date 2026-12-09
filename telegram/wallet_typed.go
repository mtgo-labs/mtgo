package telegram

import (
	"context"
	"fmt"

	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// The methods of this file are the typed companions of the wallet methods:
// the same requests, answered with the wrappers of the telegram/types
// package instead of the raw objects. The raw methods stay as they are.

// GetWalletStateTyped is [WalletMethods.GetWalletState] answering with a
// [types.TonWalletState]. A wallet that is still being created is reported
// with IsBeingCreated set instead of a nil state.
//
// Returns an error if the RPC call fails.
func (c *WalletMethods) GetWalletStateTyped(ctx context.Context) (*types.TonWalletState, error) {
	c.Log.Debug("GetWalletStateTyped")
	result, err := c.Raw().WalletGetState(ctx)
	if err != nil {
		return nil, fmt.Errorf("get wallet state: %w", err)
	}
	state := types.ParseTonWalletState(result)
	if state == nil {
		return nil, fmt.Errorf("get wallet state: unexpected result %T", result)
	}
	return state, nil
}

// walletUserAddresses sends the request behind the address listings of this
// file.
func (c *WalletMethods) walletUserAddresses(ctx context.Context, userIDs []int64, addresses []string, force bool) (*tg.WalletUserAddresses, error) {
	req := &tg.WalletGetUserAddressesRequest{
		Force:     force,
		Addresses: addresses,
	}
	for _, id := range userIDs {
		user, err := resolveUserID(ctx, c.Client, id)
		if err != nil {
			return nil, fmt.Errorf("resolve user: %w", err)
		}
		req.ID = append(req.ID, user)
	}
	result, err := c.Raw().WalletGetUserAddresses(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("get wallet user addresses: %w", err)
	}
	return result, nil
}

// typedWalletAddresses converts the addresses of a response, each carrying
// the owner the response names.
func typedWalletAddresses(result *tg.WalletUserAddresses) []*types.UserTonWalletAddress {
	pm := types.NewPeerMapFromClasses(result.Users, nil)
	found := make([]*types.UserTonWalletAddress, 0, len(result.Addresses))
	for _, address := range result.Addresses {
		if parsed := types.ParseUserTonWalletAddress(address, pm); parsed != nil {
			found = append(found, parsed)
		}
	}
	return found
}

// GetWalletUserAddressesTyped is [WalletMethods.GetWalletUserAddresses]
// answering with [types.UserTonWalletAddress] values, each carrying the user
// who owns the wallet.
//
// Returns an error if a user cannot be resolved or the RPC call fails.
func (c *WalletMethods) GetWalletUserAddressesTyped(ctx context.Context, userIDs []int64, addresses []string, force bool) ([]*types.UserTonWalletAddress, error) {
	c.Log.Debugf("GetWalletUserAddressesTyped users=%d addresses=%d", len(userIDs), len(addresses))
	result, err := c.walletUserAddresses(ctx, userIDs, addresses, force)
	if err != nil {
		return nil, err
	}
	return typedWalletAddresses(result), nil
}

// GetWalletAddress returns the owner and the public key of the wallet with
// the given address in the TON blockchain. Nil when the server knows no such
// wallet.
//
// Returns an error if the RPC call fails.
//
// Example:
//
//	wallet, err := client.GetWalletAddress(ctx, "0:1234abcd")
func (c *WalletMethods) GetWalletAddress(ctx context.Context, address string) (*types.UserTonWalletAddress, error) {
	c.Log.Debugf("GetWalletAddress address=%q", address)
	result, err := c.walletUserAddresses(ctx, nil, []string{address}, false)
	if err != nil {
		return nil, err
	}
	if addresses := typedWalletAddresses(result); len(addresses) > 0 {
		return addresses[0], nil
	}
	return nil, nil
}

// CreateWallet creates a wallet for a user who has none yet, and returns its
// address. Nil when the server reports no wallet for the user.
//
// Returns an error if the user cannot be resolved or the RPC call fails.
//
// Example:
//
//	wallet, err := client.CreateWallet(ctx, userID)
func (c *WalletMethods) CreateWallet(ctx context.Context, userID int64) (*types.UserTonWalletAddress, error) {
	c.Log.Debugf("CreateWallet user_id=%d", userID)
	addresses, err := c.GetWalletUserAddressesTyped(ctx, []int64{userID}, nil, true)
	if err != nil {
		return nil, err
	}
	if len(addresses) == 0 {
		return nil, nil
	}
	return addresses[0], nil
}

// DeleteWallet deletes the wallet of the logged-in user, replacing it with an
// empty one, and returns the new state of the wallet. Pass the password of
// the account when it has two-factor authentication enabled.
//
// Returns an error if the RPC call fails.
//
// Example:
//
//	state, err := client.DeleteWallet(ctx, password)
func (c *WalletMethods) DeleteWallet(ctx context.Context, password string) (*types.TonWalletState, error) {
	c.Log.Debug("DeleteWallet")
	result, err := c.ReplaceWallet(ctx, &tg.InputWalletNew{}, password)
	if err != nil {
		return nil, err
	}
	return types.ParseTonWalletState(result), nil
}

// GetProofChallengeTyped is [WalletMethods.GetProofChallenge] answering with
// a [types.TonWalletOwnershipProofChallenge].
//
// Returns an error if the RPC call fails.
func (c *WalletMethods) GetProofChallengeTyped(ctx context.Context) (*types.TonWalletOwnershipProofChallenge, error) {
	challenge, err := c.GetProofChallenge(ctx)
	if err != nil {
		return nil, err
	}
	return types.ParseTonWalletOwnershipProofChallenge(challenge), nil
}

// GetWalletStakingInfoTyped is [WalletMethods.GetWalletStakingInfo] answering
// with a [types.TonWalletStakingInfo].
//
// Returns an error if the RPC call fails.
func (c *WalletMethods) GetWalletStakingInfoTyped(ctx context.Context) (*types.TonWalletStakingInfo, error) {
	info, err := c.GetWalletStakingInfo(ctx)
	if err != nil {
		return nil, err
	}
	return types.ParseTonWalletStakingInfo(info), nil
}

// GetWalletStakeTransactionTyped is [WalletMethods.GetWalletStakeTransaction]
// answering with a [types.TonWalletStakingTransaction].
//
// Returns an error if the RPC call fails.
func (c *WalletMethods) GetWalletStakeTransactionTyped(ctx context.Context, amount int64, stakeAll bool) (*types.TonWalletStakingTransaction, error) {
	transaction, err := c.GetWalletStakeTransaction(ctx, amount, stakeAll)
	if err != nil {
		return nil, err
	}
	return types.ParseTonWalletStakingTransaction(transaction), nil
}

// GetWalletUnstakeTransactionTyped is
// [WalletMethods.GetWalletUnstakeTransaction] answering with a
// [types.TonWalletStakingTransaction].
//
// Returns an error if the RPC call fails.
func (c *WalletMethods) GetWalletUnstakeTransactionTyped(ctx context.Context, amount int64, withdrawAll bool) (*types.TonWalletStakingTransaction, error) {
	transaction, err := c.GetWalletUnstakeTransaction(ctx, amount, withdrawAll)
	if err != nil {
		return nil, err
	}
	return types.ParseTonWalletStakingTransaction(transaction), nil
}
