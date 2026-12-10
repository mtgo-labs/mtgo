package telegram

import (
	"context"
	"fmt"

	"github.com/mtgo-labs/mtgo/telegram/peers"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// SetProfilePhoto uploads and sets a new profile photo for the current user.
// The photo parameter must be a valid InputFileClass (e.g. an uploaded file).
// Returns an error if the client is not connected or the upload fails.
func (c *UserMethods) SetProfilePhoto(ctx context.Context, photo tg.InputFileClass) error {
	if err := c.ensureConnectedContext(ctx); err != nil {
		return err
	}

	c.Log.Debug("SetProfilePhoto")

	rpc := c.Raw()
	_, err := rpc.PhotosUploadProfilePhoto(ctx, &tg.PhotosUploadProfilePhotoRequest{
		Flags: (1 << 0),
		File:  photo,
	})
	if err != nil {
		return fmt.Errorf("upload profile photo: %w", err)
	}

	return nil
}

// SetUsername updates the current user's username. The username must comply
// with Telegram's naming rules. Returns an error if the client is not
// connected or the update request fails.
func (c *UserMethods) SetUsername(ctx context.Context, username string) error {
	if err := c.ensureConnectedContext(ctx); err != nil {
		return err
	}

	c.Log.Debugf("SetUsername username=%s", username)

	rpc := c.Raw()
	_, err := rpc.AccountUpdateUsername(ctx, &tg.AccountUpdateUsernameRequest{
		Username: username,
	})
	if err != nil {
		return fmt.Errorf("update username: %w", err)
	}

	return nil
}

// SetBio updates the current user's bio/about text. The bio must not exceed
// Telegram's length limit. Returns an error if the client is not connected
// or the update request fails.
func (c *UserMethods) SetBio(ctx context.Context, bio string) error {
	if err := c.ensureConnectedContext(ctx); err != nil {
		return err
	}

	c.Log.Debug("SetBio")

	rpc := c.Raw()
	_, err := rpc.AccountUpdateProfile(ctx, &tg.AccountUpdateProfileRequest{
		About: bio,
	})
	if err != nil {
		return fmt.Errorf("update bio: %w", err)
	}

	return nil
}

// DeleteProfilePhoto deletes a profile photo by its ID. Returns an error if
// the client is not connected or the deletion request fails.
func (c *UserMethods) DeleteProfilePhoto(ctx context.Context, photoID int64) error {
	if err := c.ensureConnectedContext(ctx); err != nil {
		return err
	}

	c.Log.Debugf("DeleteProfilePhoto id=%d", photoID)

	rpc := c.Raw()
	_, err := rpc.PhotosDeletePhotos(ctx, &tg.PhotosDeletePhotosRequest{
		ID: []tg.InputPhotoClass{&tg.InputPhoto{ID: photoID}},
	})
	if err != nil {
		return fmt.Errorf("delete profile photo: %w", err)
	}

	return nil
}

// GetProfilePhotosOption configures pagination and filtering options for
// GetProfilePhotos. All fields are optional; zero values are replaced with
// sensible defaults.
type GetProfilePhotosOption struct {
	// Offset is the number of photos to skip before returning results.
	Offset int32
	// Limit is the maximum number of photos to return across all pages. Zero
	// returns every photo.
	Limit int32
	// MaxID is the maximum photo ID to return; only photos with a smaller ID
	// are included. Use 0 to disable this filter.
	MaxID int64
}

// GetProfilePhotos returns the profile photos of a user, basic group or
// channel, newest first, fetching as many pages as needed to reach the limit
// of opts (0 returns every photo). A channel lists its current photo first,
// followed by the photos of its photo history, which only user accounts can
// read.
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - userID: identifier of the target user or chat
//   - opts: optional offset, maximum number of photos and highest photo ID
//
// Returns the photos on success.
//
// Returns an error if:
//   - the peer cannot be resolved
//   - an RPC call fails
func (c *UserMethods) GetProfilePhotos(ctx context.Context, userID int64, opts ...*GetProfilePhotosOption) ([]*types.ChatPhoto, error) {
	if err := c.ensureConnectedContext(ctx); err != nil {
		return nil, err
	}

	c.Log.Debugf("GetProfilePhotos user_id=%d", userID)

	opt := getOptDef(&GetProfilePhotosOption{}, opts...)
	total := listingTotal(int(opt.Limit))
	size := int32(pageLimit(total, userPhotosPageSize))
	peer, err := resolvePeer(ctx, c.Client, userID)
	if err != nil {
		return nil, fmt.Errorf("resolve user: %w", err)
	}
	if channel, ok := peer.(*tg.InputPeerChannel); ok {
		return c.channelPhotos(ctx, channel, opt.Offset, total, size)
	}
	user, err := peers.InputPeerToUser(peer)
	if err != nil {
		return nil, fmt.Errorf("resolve user: %w", err)
	}

	photos := make([]*types.ChatPhoto, 0)
	for offset := opt.Offset; ; {
		result, err := c.Raw().PhotosGetUserPhotos(ctx, &tg.PhotosGetUserPhotosRequest{
			UserID: user,
			Offset: offset,
			MaxID:  opt.MaxID,
			Limit:  size,
		})
		if err != nil {
			return nil, fmt.Errorf("get user photos: %w", err)
		}
		var page []tg.PhotoClass
		switch v := result.(type) {
		case *tg.PhotosPhotos:
			page = v.Photos
		case *tg.PhotosPhotosSlice:
			page = v.Photos
		default:
			return nil, fmt.Errorf("unexpected photos type %T", result)
		}
		found := make([]*types.ChatPhoto, 0, len(page))
		for _, p := range page {
			if photo, ok := p.(*tg.Photo); ok {
				if parsed := types.ParseChatPhoto(photo); parsed != nil {
					found = append(found, parsed)
				}
			}
		}
		if len(found) == 0 {
			break
		}
		photos = append(photos, found...)
		if len(photos) >= total {
			break
		}
		offset += int32(len(found))
	}
	return trimListing(photos, total), nil
}

// channelPhotos lists the current photo of a channel and then the photos of
// its history.
func (c *UserMethods) channelPhotos(ctx context.Context, channel *tg.InputPeerChannel, offset int32, total int, size int32) ([]*types.ChatPhoto, error) {
	photos := make([]*types.ChatPhoto, 0)
	result, err := c.Raw().ChannelsGetFullChannel(ctx, &tg.ChannelsGetFullChannelRequest{
		Channel: &tg.InputChannel{ChannelID: channel.ChannelID, AccessHash: channel.AccessHash},
	})
	if err != nil {
		return nil, fmt.Errorf("get full channel: %w", err)
	}
	var current *types.ChatPhoto
	if full, ok := result.(*tg.MessagesChatFull); ok {
		if chat, ok := full.FullChat.(*tg.ChannelFull); ok {
			if photo, ok := chat.ChatPhoto.(*tg.Photo); ok {
				current = types.ParseChatPhoto(photo)
			}
		}
	}
	if current != nil {
		photos = append(photos, current)
		if len(photos) >= total {
			return photos, nil
		}
	}
	// Only user accounts can read the photo history of a channel.
	if c.IsBot() {
		return photos, nil
	}
	for skipped := offset; ; {
		found, err := c.channelPhotosPage(ctx, channel, skipped, size)
		if err != nil {
			return nil, err
		}
		if len(found) == 0 {
			break
		}
		for _, photo := range found {
			if current != nil && photo.BigPhotoUniqueID == current.BigPhotoUniqueID {
				continue
			}
			photos = append(photos, photo)
			if len(photos) >= total {
				return photos, nil
			}
		}
		// A short page is the last one.
		if len(found) < int(size) {
			break
		}
		skipped += int32(len(found))
	}
	return photos, nil
}

// channelPhotosPage returns the photos of one page of the photo history of a
// channel: the photos its photo was changed to.
func (c *UserMethods) channelPhotosPage(ctx context.Context, channel *tg.InputPeerChannel, offset, size int32) ([]*types.ChatPhoto, error) {
	result, err := c.Raw().MessagesSearch(ctx, &tg.MessagesSearchRequest{
		Peer:      channel,
		Filter:    &tg.InputMessagesFilterChatPhotos{},
		AddOffset: offset,
		Limit:     size,
	})
	if err != nil {
		return nil, fmt.Errorf("search chat photos: %w", err)
	}
	var messages []tg.MessageClass
	switch v := result.(type) {
	case *tg.MessagesMessages:
		messages = v.Messages
	case *tg.MessagesMessagesSlice:
		messages = v.Messages
	case *tg.MessagesChannelMessages:
		messages = v.Messages
	default:
		return nil, fmt.Errorf("search chat photos: unexpected result %T", result)
	}
	photos := make([]*types.ChatPhoto, 0, len(messages))
	for _, message := range messages {
		service, ok := message.(*tg.MessageService)
		if !ok {
			continue
		}
		action, ok := service.Action.(*tg.MessageActionChatEditPhoto)
		if !ok {
			continue
		}
		if photo, ok := action.Photo.(*tg.Photo); ok {
			if parsed := types.ParseChatPhoto(photo); parsed != nil {
				photos = append(photos, parsed)
			}
		}
	}
	return photos, nil
}
