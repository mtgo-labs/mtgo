package types

import (
	"strconv"
	"time"

	"github.com/mtgo-labs/mtgo/tg"
)

// UserTonWalletAddress is the TON wallet address of a user.
type UserTonWalletAddress struct {
	// WalletAddress is the address of the wallet.
	WalletAddress string
	// PublicKey is the public key of the wallet.
	PublicKey []byte
	// User is the owner of the wallet. Nil when the server named the owner
	// without sending the user.
	User *User
}

// ParseUserTonWalletAddress converts a wallet address into a
// UserTonWalletAddress. Nil when raw is nil. The owner is looked up in pm.
func ParseUserTonWalletAddress(raw *tg.WalletUserAddress, pm *PeerMap) *UserTonWalletAddress {
	if raw == nil {
		return nil
	}
	address := &UserTonWalletAddress{
		WalletAddress: raw.Address,
		PublicKey:     raw.PublicKey,
	}
	if pm != nil {
		if user, ok := pm.Users[raw.UserID]; ok {
			address.User = ParseUser(user)
		}
	}
	return address
}

// TonWalletState is the state of the TON wallet of the logged-in user.
type TonWalletState struct {
	// WalletAddress is the address of the wallet.
	WalletAddress string
	// PublicKey is the public key of the wallet.
	PublicKey []byte
	// GramAmount is the balance of the wallet in nanograms.
	GramAmount int64
	// IsBeingCreated is true while the wallet is still being created. The
	// other fields are then unset.
	IsBeingCreated bool
	// IsBackupEnabled is true when the wallet's secret phrase backup is
	// enabled.
	IsBackupEnabled bool
	// CanEnableBackup is true when the secret phrase backup can be enabled.
	CanEnableBackup bool
	// CanExportPhrase is true when the secret phrase can be exported.
	CanExportPhrase bool
}

// ParseTonWalletState converts a wallet state into a TonWalletState. Nil
// when raw is nil or is of an unknown kind.
func ParseTonWalletState(raw tg.WalletStateClass) *TonWalletState {
	switch r := raw.(type) {
	case nil:
		return nil
	case *tg.WalletStateEmpty:
		if r == nil {
			return nil
		}
		return &TonWalletState{IsBeingCreated: r.Creating}
	case *tg.WalletState:
		if r == nil {
			return nil
		}
		return &TonWalletState{
			WalletAddress:   r.Address,
			PublicKey:       r.PublicKey,
			GramAmount:      r.Balance,
			IsBackupEnabled: r.BackupEnabled,
			CanEnableBackup: r.CanEnableBackup,
			CanExportPhrase: r.CanExportPhrase,
		}
	}
	return nil
}

// TonWalletStakingInfo is the staking information of a TON wallet.
type TonWalletStakingInfo struct {
	// IsHalted is true when staking is paused.
	IsHalted bool
	// AreDepositsClosed is true when new deposits are not accepted.
	AreDepositsClosed bool
	// AnnualRate is the annual percentage rate of the staking reward.
	AnnualRate float64
	// StakedAmount is the staked amount in nanograms.
	StakedAmount int64
	// AvailableAmount is the amount available for withdrawal in nanograms.
	AvailableAmount int64
	// PendingAmount is the amount pending in nanograms.
	PendingAmount int64
	// RoundCloseDate is the time the staking round closes at. Zero when the
	// server named none.
	RoundCloseDate time.Time
}

// ParseTonWalletStakingInfo converts staking information into a
// TonWalletStakingInfo. Nil when raw is nil.
func ParseTonWalletStakingInfo(raw *tg.WalletStakingInfo) *TonWalletStakingInfo {
	if raw == nil {
		return nil
	}
	return &TonWalletStakingInfo{
		IsHalted:          raw.Halted,
		AreDepositsClosed: raw.DepositsClosed,
		AnnualRate:        raw.Apr,
		StakedAmount:      raw.Staked,
		AvailableAmount:   raw.Available,
		PendingAmount:     raw.PendingTon,
		RoundCloseDate:    time.Unix(int64(raw.RoundClosesAt), 0),
	}
}

// TonWalletStakingTransaction is a prepared TON wallet transaction that
// stakes or unstakes grams.
type TonWalletStakingTransaction struct {
	// DestinationAddress is the address the grams go to.
	DestinationAddress string
	// GramAmount is the amount of the transaction in nanograms.
	GramAmount int64
	// Body is the signed body of the transaction.
	Body []byte
}

// ParseTonWalletStakingTransaction converts a prepared staking transaction
// into a TonWalletStakingTransaction. Nil when raw is nil.
func ParseTonWalletStakingTransaction(raw *tg.WalletStakingPrepared) *TonWalletStakingTransaction {
	if raw == nil {
		return nil
	}
	return &TonWalletStakingTransaction{
		DestinationAddress: raw.Destination,
		GramAmount:         raw.Value,
		Body:               raw.Body,
	}
}

// TonWalletOwnershipProofChallenge is a challenge to prove the ownership of
// a TON wallet: sign its payload with the wallet's private key.
type TonWalletOwnershipProofChallenge struct {
	// Payload is the payload to sign.
	Payload string
	// Expires is the time the challenge stops being valid. Zero when the
	// server named none.
	Expires time.Time
	// Domain is the domain the challenge is valid for.
	Domain string
}

// ParseTonWalletOwnershipProofChallenge converts a proof challenge into a
// TonWalletOwnershipProofChallenge. Nil when raw is nil.
func ParseTonWalletOwnershipProofChallenge(raw *tg.WalletProofChallenge) *TonWalletOwnershipProofChallenge {
	if raw == nil {
		return nil
	}
	return &TonWalletOwnershipProofChallenge{
		Payload: raw.Payload,
		Expires: time.Unix(int64(raw.Expires), 0),
		Domain:  raw.Domain,
	}
}

// TonWalletOwnershipProof proves the ownership of a TON wallet: a challenge
// signed with the wallet's private key.
type TonWalletOwnershipProof struct {
	// PublicKey is the public key of the wallet.
	PublicKey []byte
	// Timestamp is the Unix time the challenge was signed at. It must match
	// the time the challenge was received at.
	Timestamp int64
	// Signature is the challenge payload signed with the wallet's private key.
	Signature []byte
}

// AreaPosition is where an item sits on a media area: the fractions of the
// width and the height it starts at and takes up.
type AreaPosition struct {
	X        float64
	Y        float64
	Width    float64
	Height   float64
	Rotation float64
	Radius   float64
}

// ParseAreaPosition converts media area coordinates into an AreaPosition.
// Nil when raw is nil.
func ParseAreaPosition(raw *tg.MediaAreaCoordinates) *AreaPosition {
	if raw == nil {
		return nil
	}
	return &AreaPosition{
		X:        raw.X,
		Y:        raw.Y,
		Width:    raw.W,
		Height:   raw.H,
		Rotation: raw.Rotation,
		Radius:   raw.Radius,
	}
}

// TonNftAttribute is an attribute of an NFT in the TON blockchain.
type TonNftAttribute struct {
	// TraitType is the kind of the attribute.
	TraitType string
	// Value is the value of the attribute.
	Value string
}

// ParseTonNftAttribute converts an NFT attribute into a TonNftAttribute. Nil
// when raw is nil.
func ParseTonNftAttribute(raw *tg.WalletNftAttribute) *TonNftAttribute {
	if raw == nil {
		return nil
	}
	return &TonNftAttribute{TraitType: raw.TraitType, Value: raw.Value}
}

// TonNft is an NFT in the TON blockchain.
type TonNft struct {
	// Address is the address of the NFT.
	Address string
	// CollectionAddress is the address of the collection the NFT belongs to.
	// It is empty when unknown.
	CollectionAddress string
	// Index is the position of the NFT among all NFTs of its collection, as
	// a decimal number.
	Index string
	// Name is the name of the NFT, when known.
	Name string
	// Description is the description of the NFT, when known.
	Description string
	// Attributes are the attributes of the NFT, when known.
	Attributes []*TonNftAttribute
	// Gift is the unique gift the NFT corresponds to, when it is one.
	Gift *Gift
}

// ParseTonNft converts an NFT into a TonNft. Nil when raw is nil.
func ParseTonNft(raw *tg.WalletNftItem) *TonNft {
	if raw == nil {
		return nil
	}
	nft := &TonNft{
		Address:           raw.Address,
		CollectionAddress: raw.CollectionAddress,
		Index:             raw.Index,
		Name:              raw.Name,
		Description:       raw.Description,
		Gift:              ParseGift(raw.Gift),
	}
	for _, attribute := range raw.Attributes {
		if parsed := ParseTonNftAttribute(attribute); parsed != nil {
			nft.Attributes = append(nft.Attributes, parsed)
		}
	}
	return nft
}

// TonWalletCardSticker is a sticker on a TON wallet card.
type TonWalletCardSticker struct {
	// Position is where the sticker sits on the card.
	Position *AreaPosition
	// Nft is the NFT shown as the sticker.
	Nft *TonNft
}

// ParseTonWalletCardSticker converts a card sticker into a
// TonWalletCardSticker. Nil when raw is nil.
func ParseTonWalletCardSticker(raw *tg.WalletCardSticker) *TonWalletCardSticker {
	if raw == nil {
		return nil
	}
	return &TonWalletCardSticker{
		Position: ParseAreaPosition(raw.Coordinates),
		Nft:      ParseTonNft(raw.Nft),
	}
}

// TonWalletCard is a TON wallet card, shown on the profile page of a user.
type TonWalletCard struct {
	// Address is the address of the wallet.
	Address string
	// Amount is the balance of the wallet in the smallest units of the
	// cryptocurrency, as a decimal number.
	Amount string
	// Stickers are the stickers placed on the card.
	Stickers []*TonWalletCardSticker
	// BackgroundNFTAddress is the address of the NFT of one of the stickers,
	// whose colors are used for the background of the card. It is empty when
	// the default background is used.
	BackgroundNFTAddress string
}

// ParseTonWalletCard converts a wallet card into a TonWalletCard. Nil when
// raw is nil.
func ParseTonWalletCard(raw *tg.WalletCard) *TonWalletCard {
	if raw == nil {
		return nil
	}
	card := &TonWalletCard{
		Address:  raw.Address,
		Amount:   strconv.FormatInt(raw.Balance, 10),
		Stickers: []*TonWalletCardSticker{},
	}
	for _, sticker := range raw.Stickers {
		if parsed := ParseTonWalletCardSticker(sticker); parsed != nil {
			card.Stickers = append(card.Stickers, parsed)
		}
	}
	if raw.BgNftItem != nil {
		card.BackgroundNFTAddress = raw.BgNftItem.Address
	}
	return card
}
