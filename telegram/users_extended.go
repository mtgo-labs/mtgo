package telegram

import (
	"context"
	"fmt"

	"github.com/mtgo-labs/mtgo/internal/peerid"
	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
	"github.com/mtgo-labs/mtgo/tgerr"
)

// CheckUsername reports whether a username is free to be assigned: to the
// logged-in user when chatID is 0, otherwise to that channel or supergroup.
// An occupied username yields false; other failures, such as an invalid one,
// are returned as errors.
func (c *UserMethods) CheckUsername(ctx context.Context, chatID int64, username string) (bool, error) {
	c.Log.Debugf("CheckUsername chat_id=%d username=%s", chatID, username)
	var err error
	if chatID == 0 {
		_, err = c.Raw().AccountCheckUsername(ctx, &tg.AccountCheckUsernameRequest{Username: username})
	} else {
		channel, resolveErr := resolveChannelID(ctx, c.Client, chatID)
		if resolveErr != nil {
			return false, fmt.Errorf("resolve channel: %w", resolveErr)
		}
		_, err = c.Raw().ChannelsCheckUsername(ctx, &tg.ChannelsCheckUsernameRequest{
			Channel:  channel,
			Username: username,
		})
	}
	if err != nil {
		if tgerr.Is(err, tgerr.ErrUsernameOccupied) {
			return false, nil
		}
		return false, fmt.Errorf("check username: %w", err)
	}
	return true, nil
}

// GetSavedMusic returns the tracks of the saved music list of a user, newest
// first, fetching as many pages as needed to reach the limit (0 returns every
// track).
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - userID: identifier of the user; 0 for the logged-in user
//   - offset: number of tracks to skip before the listing starts
//   - limit: maximum number of tracks to return; 0 returns every track
//
// Returns the track documents and the total number of tracks.
func (c *UserMethods) GetSavedMusic(ctx context.Context, userID int64, offset int32, limit int32) ([]tg.DocumentClass, int32, error) {
	c.Log.Debugf("GetSavedMusic user_id=%d offset=%d limit=%d", userID, offset, limit)
	user, err := resolveUserID(ctx, c.Client, userID)
	if err != nil {
		return nil, 0, fmt.Errorf("resolve user: %w", err)
	}
	total := listingTotal(int(limit))
	size := int32(pageLimit(total, savedMusicPageSize))
	tracks := make([]tg.DocumentClass, 0)
	var count int32
	for skipped := offset; ; {
		result, err := c.Raw().UsersGetSavedMusic(ctx, &tg.UsersGetSavedMusicRequest{
			ID:     user,
			Offset: skipped,
			Limit:  size,
		})
		if err != nil {
			return nil, 0, fmt.Errorf("get saved music: %w", err)
		}
		var documents []tg.DocumentClass
		switch music := result.(type) {
		case *tg.UsersSavedMusic:
			documents, count = music.Documents, music.Count
		case *tg.UsersSavedMusicNotModified:
			count = music.Count
		default:
			return nil, 0, fmt.Errorf("get saved music: unexpected result %T", result)
		}
		if len(documents) == 0 {
			break
		}
		tracks = append(tracks, documents...)
		if len(tracks) >= total {
			break
		}
		skipped += int32(len(documents))
	}
	return trimListing(tracks, total), count, nil
}

// GetSavedMusicCount returns how many audio files a user's profile shows.
func (c *UserMethods) GetSavedMusicCount(ctx context.Context, userID int64) (int32, error) {
	c.Log.Debugf("GetSavedMusicCount user_id=%d", userID)
	_, count, err := c.GetSavedMusic(ctx, userID, 0, 1)
	return count, err
}

// GetDefaultEmojiStatuses returns the emoji statuses any user may set.
func (c *UserMethods) GetDefaultEmojiStatuses(ctx context.Context) ([]*types.EmojiStatus, error) {
	c.Log.Debugf("GetDefaultEmojiStatuses")
	result, err := c.Raw().AccountGetDefaultEmojiStatuses(ctx, &tg.AccountGetDefaultEmojiStatusesRequest{})
	if err != nil {
		return nil, fmt.Errorf("get default emoji statuses: %w", err)
	}
	statuses, ok := result.(*tg.AccountEmojiStatuses)
	if !ok {
		return nil, nil
	}
	parsed := make([]*types.EmojiStatus, 0, len(statuses.Statuses))
	for _, status := range statuses.Statuses {
		if emojiStatus := types.ParseEmojiStatus(status); emojiStatus != nil {
			parsed = append(parsed, emojiStatus)
		}
	}
	return parsed, nil
}

// SetPersonalChannel links a channel to the logged-in user's profile as
// their personal channel; channelID 0 removes the link.
func (c *UserMethods) SetPersonalChannel(ctx context.Context, channelID int64) error {
	c.Log.Debugf("SetPersonalChannel channel_id=%d", channelID)
	req := &tg.AccountUpdatePersonalChannelRequest{Channel: &tg.InputChannelEmpty{}}
	if channelID != 0 {
		channel, err := resolveChannelID(ctx, c.Client, channelID)
		if err != nil {
			return fmt.Errorf("resolve channel: %w", err)
		}
		req.Channel = channel
	}
	_, err := c.Raw().AccountUpdatePersonalChannel(ctx, req)
	return err
}

// GetProfilePhotosCount returns how many photos a user's or a channel's
// profile photo gallery contains.
func (c *UserMethods) GetProfilePhotosCount(ctx context.Context, userID int64) (int32, error) {
	c.Log.Debugf("GetProfilePhotosCount user_id=%d", userID)
	if peerid.IsMarkedChannel(userID) {
		return c.channelPhotosCount(ctx, userID)
	}
	user, err := resolveUserID(ctx, c.Client, userID)
	if err != nil {
		return 0, fmt.Errorf("resolve user: %w", err)
	}
	result, err := c.Raw().PhotosGetUserPhotos(ctx, &tg.PhotosGetUserPhotosRequest{
		UserID: user,
		Limit:  1,
	})
	if err != nil {
		return 0, fmt.Errorf("get user photos: %w", err)
	}
	switch photos := result.(type) {
	case *tg.PhotosPhotos:
		return int32(len(photos.Photos)), nil
	case *tg.PhotosPhotosSlice:
		return photos.Count, nil
	default:
		return 0, fmt.Errorf("get user photos: unexpected result %T", result)
	}
}

// channelPhotosCount counts the photos of a channel's photo gallery through
// the message search counters.
func (c *UserMethods) channelPhotosCount(ctx context.Context, channelID int64) (int32, error) {
	peer, err := resolvePeer(ctx, c.Client, channelID)
	if err != nil {
		return 0, fmt.Errorf("resolve channel: %w", err)
	}
	result, err := c.Raw().MessagesGetSearchCounters(ctx, &tg.MessagesGetSearchCountersRequest{
		Peer:    peer,
		Filters: []tg.MessagesFilterClass{&tg.InputMessagesFilterChatPhotos{}},
	})
	if err != nil {
		return 0, fmt.Errorf("get search counters: %w", err)
	}
	counters, ok := result.(*tg.GenericVector)
	if !ok || len(counters.Items) == 0 {
		return 0, fmt.Errorf("get search counters: unexpected result %T", result)
	}
	if counter, ok := counters.Items[0].(*tg.MessagesDialogsSlice); ok {
		return counter.Count, nil
	}
	return 0, fmt.Errorf("get search counters: unexpected counter type %T", counters.Items[0])
}

// SetProfileAccentColor sets the accent color palette and background emoji
// shown next to the logged-in user's name. Passing 0 clears either value.
func (c *UserMethods) SetProfileAccentColor(ctx context.Context, profileAccentColorID int32, backgroundCustomEmojiID int64) error {
	c.Log.Debugf("SetProfileAccentColor color=%d emoji=%d", profileAccentColorID, backgroundCustomEmojiID)
	req := &tg.AccountUpdateColorRequest{ForProfile: true}
	if profileAccentColorID != 0 || backgroundCustomEmojiID != 0 {
		req.Color = &tg.PeerColor{
			Color:             profileAccentColorID,
			BackgroundEmojiID: backgroundCustomEmojiID,
		}
	}
	_, err := c.Raw().AccountUpdateColor(ctx, req)
	return err
}

// SetUpgradedGiftColors colors the logged-in user's name with the color
// scheme of an upgraded gift they own or host.
func (c *UserMethods) SetUpgradedGiftColors(ctx context.Context, upgradedGiftColorsID int64) error {
	c.Log.Debugf("SetUpgradedGiftColors gift=%d", upgradedGiftColorsID)
	_, err := c.Raw().AccountUpdateColor(ctx, &tg.AccountUpdateColorRequest{
		Color: &tg.InputPeerColorCollectible{CollectibleID: upgradedGiftColorsID},
	})
	return err
}

// SetInactiveSessionTTL sets the number of days of inactivity after which
// sessions terminate themselves (1 to 366).
func (c *AccountMethods) SetInactiveSessionTTL(ctx context.Context, inactiveSessionTTLDays int32) error {
	c.Log.Debugf("SetInactiveSessionTTL days=%d", inactiveSessionTTLDays)
	_, err := c.Raw().AccountSetAuthorizationTTL(ctx, &tg.AccountSetAuthorizationTTLRequest{
		AuthorizationTTLDays: inactiveSessionTTLDays,
	})
	return err
}

// AddProfileAudio adds an audio file to the front of the logged-in user's
// profile audio. file may be a local path, a URL, or an uploaded file's ID;
// duration, performer, and title come from the audio options.
func (c *AccountMethods) AddProfileAudio(ctx context.Context, file *InputFile, opts ...*params.SendAudio) error {
	c.Log.Debugf("AddProfileAudio")
	if file == nil {
		return ErrInputFileEmpty
	}
	opt := params.GetOptDef(&params.SendAudio{}, opts...)
	if opt.FileName != "" && file.GetFileName() == "" {
		file.SetFileName(opt.FileName)
	}
	media, err := resolveFile(ctx, file, c.Client, mediaKindAudio)
	if err != nil {
		return fmt.Errorf("add profile audio: %w", err)
	}
	if uploaded, ok := media.(*tg.InputMediaUploadedDocument); ok {
		mimeType := GuessMIMEType(file.GetFileName())
		attributes := buildAudioAttributes(file.GetFileName(), opt.Duration, opt.Performer, opt.Title)
		media = buildInputMediaUploadedDocument(uploaded.File, nil, mimeType, attributes)
		var reference tg.InputMediaClass
		if reference, err = c.uploadMediaReference(ctx, &tg.InputPeerSelf{}, media); err != nil {
			return fmt.Errorf("add profile audio: %w", err)
		}
		media = reference
	}
	// Profile audio is stored by document, so uploads and URLs must first be
	// saved as a document; a file ID already refers to one.
	if saved, ok := media.(*tg.InputMediaDocument); ok {
		_, err = c.Raw().AccountSaveMusic(ctx, &tg.AccountSaveMusicRequest{ID: saved.ID})
		return err
	}
	if reference, err := c.uploadMediaReference(ctx, &tg.InputPeerSelf{}, media); err == nil {
		if document, ok := reference.(*tg.InputMediaDocument); ok {
			_, err = c.Raw().AccountSaveMusic(ctx, &tg.AccountSaveMusicRequest{ID: document.ID})
			return err
		}
		return fmt.Errorf("add profile audio: unexpected upload result %T", reference)
	} else {
		return fmt.Errorf("add profile audio: %w", err)
	}
}

// RemoveProfileAudio removes an audio file from the logged-in user's profile.
func (c *AccountMethods) RemoveProfileAudio(ctx context.Context, document tg.InputDocumentClass) error {
	c.Log.Debugf("RemoveProfileAudio")
	_, err := c.Raw().AccountSaveMusic(ctx, &tg.AccountSaveMusicRequest{
		ID:     document,
		Unsave: true,
	})
	return err
}

// SetProfileAudioPosition moves an audio file of the logged-in user's profile
// after another one; a nil after moves it to the front.
func (c *AccountMethods) SetProfileAudioPosition(ctx context.Context, document, after tg.InputDocumentClass) error {
	c.Log.Debugf("SetProfileAudioPosition")
	_, err := c.Raw().AccountSaveMusic(ctx, &tg.AccountSaveMusicRequest{
		ID:      document,
		AfterID: after,
	})
	return err
}

// GetChatAudios returns the audio tracks of the saved music list of a user,
// newest first, fetching as many pages as needed to reach the limit (0
// returns every track).
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - chatID: identifier of the user; 0 for the logged-in user
//   - limit: maximum number of tracks to return; 0 returns every track
//
// Returns the tracks on success.
//
// Returns an error if:
//   - the user cannot be resolved
//   - an RPC call fails
func (c *UserMethods) GetChatAudios(ctx context.Context, chatID int64, limit int) ([]*types.Document, error) {
	user, err := resolveUserID(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve user: %w", err)
	}
	total := listingTotal(limit)
	size := int32(pageLimit(total, savedMusicPageSize))
	audios := make([]*types.Document, 0)
	for offset := int32(0); ; {
		result, err := c.Raw().UsersGetSavedMusic(ctx, &tg.UsersGetSavedMusicRequest{
			ID:     user,
			Offset: offset,
			Limit:  size,
		})
		if err != nil {
			return nil, fmt.Errorf("get saved music: %w", err)
		}
		music, ok := result.(*tg.UsersSavedMusic)
		if !ok {
			if _, modified := result.(*tg.UsersSavedMusicNotModified); !modified {
				return nil, fmt.Errorf("get saved music: unexpected result %T", result)
			}
			break
		}
		// Only the audio documents of the page are tracks.
		found := make([]*types.Document, 0, len(music.Documents))
		for _, doc := range music.Documents {
			if document, ok := doc.(*tg.Document); ok && hasAudioAttribute(document) {
				if parsed := types.ParseDocument(document); parsed != nil {
					found = append(found, parsed)
				}
			}
		}
		if len(found) == 0 {
			break
		}
		audios = append(audios, found...)
		if len(audios) >= total {
			break
		}
		offset += int32(len(found))
	}
	return trimListing(audios, total), nil
}

// hasAudioAttribute reports whether a document is an audio track.
func hasAudioAttribute(document *tg.Document) bool {
	for _, attribute := range document.Attributes {
		if _, ok := attribute.(*tg.DocumentAttributeAudio); ok {
			return true
		}
	}
	return false
}
