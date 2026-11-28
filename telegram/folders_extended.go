package telegram

import (
	"context"
	"fmt"

	"github.com/mtgo-labs/mtgo/telegram/types"
)

// GetChatsForFolderInviteLink returns the chats of a folder that can be
// shared through a folder invite link: the channels, supergroups, and forums
// among the folder's pinned and included chats. Folders that use exclusion
// rules or include whole categories (contacts, non-contacts, bots, groups, or
// channels) cannot be shared, so they yield no chats.
func (c *FolderMethods) GetChatsForFolderInviteLink(ctx context.Context, folderID int32) ([]*types.Chat, error) {
	c.Log.Debugf("GetChatsForFolderInviteLink folder_id=%d", folderID)
	folders, err := c.GetFolders(ctx)
	if err != nil {
		return nil, fmt.Errorf("get chats for folder invite link: %w", err)
	}
	for _, folder := range folders {
		if folder.ID != folderID {
			continue
		}
		if !isShareableFolder(folder) {
			return nil, nil
		}
		chats := make([]*types.Chat, 0, len(folder.PinnedChats)+len(folder.IncludedChats))
		for _, group := range [2][]*types.Chat{folder.PinnedChats, folder.IncludedChats} {
			for _, chat := range group {
				switch chat.Type {
				case types.ChatTypeForum, types.ChatTypeSupergroup, types.ChatTypeChannel:
					chats = append(chats, chat)
				}
			}
		}
		return chats, nil
	}
	return nil, fmt.Errorf("%w: %d", ErrFolderNotFound, folderID)
}

func isShareableFolder(folder *types.Folder) bool {
	return len(folder.ExcludedChats) == 0 &&
		!folder.ExcludeMuted &&
		!folder.ExcludeRead &&
		!folder.ExcludeArchived &&
		!folder.IncludeContacts &&
		!folder.IncludeNonContacts &&
		!folder.IncludeBots &&
		!folder.IncludeGroups &&
		!folder.IncludeChannels
}
