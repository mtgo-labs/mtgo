package telegram

import (
	"context"
	"fmt"

	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// GetChatSettings returns the settings and metadata of a peer: what the
// caller may do with it (report, block, add to contacts, invite members) and
// public profile details such as the registration month.
func (c *ChatMethods) GetChatSettings(ctx context.Context, chatID int64) (*types.ChatSettings, error) {
	c.Log.Debugf("GetChatSettings chat_id=%d", chatID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}
	result, err := c.Raw().MessagesGetPeerSettings(ctx, &tg.MessagesGetPeerSettingsRequest{
		Peer: peer,
	})
	if err != nil {
		return nil, fmt.Errorf("get peer settings: %w", err)
	}
	page, ok := result.(*tg.MessagesPeerSettings)
	if !ok {
		return nil, fmt.Errorf("get peer settings: unexpected result %T", result)
	}
	settings, ok := page.Settings.(*tg.PeerSettings)
	if !ok {
		return nil, fmt.Errorf("get peer settings: unexpected settings type %T", page.Settings)
	}
	return types.ParseChatSettings(settings, rawUserMap(page.Users)), nil
}

// rawUserMap indexes raw user classes by ID for the types parsers that take
// a map[int64]tg.UserClass.
func rawUserMap(users []tg.UserClass) map[int64]tg.UserClass {
	m := make(map[int64]tg.UserClass, len(users))
	for _, u := range users {
		if user, ok := u.(*tg.User); ok {
			m[user.ID] = u
		}
	}
	return m
}

// GetPersonalChannels lists the channels the logged-in user administrates
// that can be attached to their profile as a personal channel.
func (c *ChatMethods) GetPersonalChannels(ctx context.Context) ([]*types.Chat, error) {
	c.Log.Debugf("GetPersonalChannels")
	result, err := c.Raw().ChannelsGetAdminedPublicChannels(ctx, &tg.ChannelsGetAdminedPublicChannelsRequest{
		ForPersonal: true,
	})
	if err != nil {
		return nil, fmt.Errorf("get personal channels: %w", err)
	}
	return chatsFromMessagesChats(result)
}

func chatsFromMessagesChats(result tg.ChatsClass) ([]*types.Chat, error) {
	var raw []tg.ChatClass
	switch v := result.(type) {
	case *tg.MessagesChats:
		raw = v.Chats
	case *tg.MessagesChatsSlice:
		raw = v.Chats
	default:
		return nil, fmt.Errorf("unexpected chats type %T", result)
	}
	chats := make([]*types.Chat, 0, len(raw))
	for _, ch := range raw {
		if parsed := types.ParseChatFromChat(ch); parsed != nil {
			chats = append(chats, parsed)
		}
	}
	return chats, nil
}

// GetDialogsCount returns the number of dialogs of the logged-in user.
// pinnedOnly counts only pinned dialogs; fromArchive selects the archive
// folder (true) or the main list (false), and nil counts both.
func (c *ChatMethods) GetDialogsCount(ctx context.Context, pinnedOnly bool, fromArchive *bool) (int, error) {
	c.Log.Debugf("GetDialogsCount pinned=%v", pinnedOnly)
	if pinnedOnly {
		req := &tg.MessagesGetPinnedDialogsRequest{}
		if fromArchive != nil && *fromArchive {
			req.FolderID = 1
		}
		result, err := c.Raw().MessagesGetPinnedDialogs(ctx, req)
		if err != nil {
			return 0, fmt.Errorf("get pinned dialogs: %w", err)
		}
		return len(result.Dialogs), nil
	}
	req := &tg.MessagesGetDialogsRequest{
		OffsetPeer: &tg.InputPeerEmpty{},
		Limit:      1,
	}
	if fromArchive != nil {
		if *fromArchive {
			req.FolderID = 1
		} else {
			// folder_id is optional: zero must still be sent to exclude the archive.
			req.Flags.Set(1)
		}
	}
	result, err := c.Raw().MessagesGetDialogs(ctx, req)
	if err != nil {
		return 0, fmt.Errorf("get dialogs: %w", err)
	}
	switch v := result.(type) {
	case *tg.MessagesDialogsSlice:
		return int(v.Count), nil
	case *tg.MessagesDialogs:
		return len(v.Dialogs), nil
	default:
		return 0, fmt.Errorf("get dialogs: unexpected result %T", result)
	}
}

// SetChatDirectMessagesGroup configures the direct-messages group of a
// channel: paidMessageStarCount is the number of Stars non-administrators pay
// per message there (0 for free), and isEnabled opens or closes the group.
// A nil isEnabled leaves the open state unchanged.
func (c *ChatMethods) SetChatDirectMessagesGroup(ctx context.Context, chatID int64, paidMessageStarCount int64, isEnabled *bool) error {
	c.Log.Debugf("SetChatDirectMessagesGroup chat_id=%d stars=%d", chatID, paidMessageStarCount)
	channel, err := resolveChannelID(ctx, c.Client, chatID)
	if err != nil {
		return fmt.Errorf("resolve channel: %w", err)
	}
	req := &tg.ChannelsUpdatePaidMessagesPriceRequest{
		Channel:               channel,
		SendPaidMessagesStars: paidMessageStarCount,
	}
	if isEnabled != nil {
		req.BroadcastMessagesAllowed = *isEnabled
	}
	_, err = c.Raw().ChannelsUpdatePaidMessagesPrice(ctx, req)
	return err
}

// GetChatShareThemeBackdrops lists the backdrop options available for shared
// chat themes.
func (c *ChatMethods) GetChatShareThemeBackdrops(ctx context.Context) ([]*tg.ShareThemeBackdropOption, error) {
	c.Log.Debugf("GetChatShareThemeBackdrops")
	result, err := c.Raw().MessagesGetShareThemeBackdrops(ctx, &tg.MessagesGetShareThemeBackdropsRequest{})
	if err != nil {
		return nil, fmt.Errorf("get share theme backdrops: %w", err)
	}
	backdrops, ok := result.(*tg.ShareThemeBackdrops)
	if !ok {
		return nil, nil
	}
	return backdrops.Backdrops, nil
}

// ToggleFolderTags enables or disables the folder tags shown next to chats
// that belong to a chat folder.
func (c *FolderMethods) ToggleFolderTags(ctx context.Context, areTagsEnabled bool) error {
	c.Log.Debugf("ToggleFolderTags enabled=%v", areTagsEnabled)
	_, err := c.Raw().MessagesToggleDialogFilterTags(ctx, &tg.MessagesToggleDialogFilterTagsRequest{
		Enabled: areTagsEnabled,
	})
	return err
}

// SetMainProfileTab selects the tab a profile opens on. chatID 0 (or "me")
// changes the logged-in user's own profile; any other chat ID must be a
// channel.
func (c *ChatMethods) SetMainProfileTab(ctx context.Context, chatID int64, tab tg.ProfileTabClass) error {
	c.Log.Debugf("SetMainProfileTab chat_id=%d", chatID)
	if chatID == 0 {
		_, err := c.Raw().AccountSetMainProfileTab(ctx, &tg.AccountSetMainProfileTabRequest{Tab: tab})
		return err
	}
	channel, err := resolveChannelID(ctx, c.Client, chatID)
	if err != nil {
		return fmt.Errorf("resolve channel: %w", err)
	}
	_, err = c.Raw().ChannelsSetMainProfileTab(ctx, &tg.ChannelsSetMainProfileTabRequest{
		Channel: channel,
		Tab:     tab,
	})
	return err
}
