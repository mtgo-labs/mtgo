package telegram

import (
	"context"
	"fmt"

	"github.com/mtgo-labs/mtgo/internal/peerid"
	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// GetDialogs retrieves the chats of the user's dialog list, most recent
// first, fetching as many pages as needed to reach the limit (0 returns every
// dialog). A dialog list that was not modified since the previous call returns
// no chats and no error.
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - limit: maximum number of dialogs to return; 0 returns every dialog
//   - offsetDate: Unix timestamp of the first dialog to start from; use 0 to
//     start from the most recent one
//   - opts: optional starting message and chat, folder, and pinned dialogs
//
// Returns the chats of the dialogs on success.
//
// Returns an error if:
//   - a peer cannot be resolved
//   - an RPC call fails
func (c *UtilityMethods) GetDialogs(ctx context.Context, limit int, offsetDate int32, opts ...*params.GetDialogs) ([]*types.Chat, error) {
	opt := params.GetOptDef(&params.GetDialogs{}, opts...)
	total := listingTotal(limit)
	size := int32(pageLimit(total, dialogsPageSize))
	offsetPeer := tg.InputPeerClass(&tg.InputPeerEmpty{})
	if opt.OffsetPeer != 0 {
		peer, err := resolvePeer(ctx, c.Client, opt.OffsetPeer)
		if err != nil {
			return nil, fmt.Errorf("resolve offset peer: %w", err)
		}
		offsetPeer = peer
	}
	chats := make([]*types.Chat, 0)
	seen := make(map[int64]struct{})
	for offsetID := opt.OffsetID; ; {
		req := &tg.MessagesGetDialogsRequest{
			ExcludePinned: opt.ExcludePinned,
			OffsetDate:    offsetDate,
			OffsetID:      offsetID,
			OffsetPeer:    offsetPeer,
			Limit:         size,
		}
		if opt.FromArchive != nil {
			// The folder is named explicitly: the archive or the main list.
			req.Flags.Set(0)
			if *opt.FromArchive {
				req.FolderID = 1
			}
		}
		result, err := c.Raw().MessagesGetDialogs(ctx, req)
		if err != nil {
			return nil, fmt.Errorf("get dialogs: %w", err)
		}
		var dialogs []tg.DialogClass
		var users []tg.UserClass
		var peerChats []tg.ChatClass
		var messages []tg.MessageClass
		switch v := result.(type) {
		case *tg.MessagesDialogs:
			dialogs, users, peerChats, messages = v.Dialogs, v.Users, v.Chats, v.Messages
		case *tg.MessagesDialogsSlice:
			dialogs, users, peerChats, messages = v.Dialogs, v.Users, v.Chats, v.Messages
		case *tg.MessagesDialogsNotModified:
			return chats, nil
		default:
			return nil, fmt.Errorf("unexpected dialogs type %T", result)
		}
		c.peersManager().Ingest(users, peerChats)
		pm := types.NewPeerMapFromClasses(users, peerChats)
		top := make(map[int64]*types.Message, len(messages))
		for _, message := range messages {
			if parsed := types.ParseMessage(message, pm); parsed != nil && !parsed.Empty && parsed.ChatID != 0 {
				top[parsed.ChatID] = parsed
			}
		}
		page := make([]*types.Chat, 0, len(dialogs))
		kept := make([]*tg.Dialog, 0, len(dialogs))
		for _, item := range dialogs {
			dialog, ok := item.(*tg.Dialog)
			if !ok || dialog.Peer == nil {
				continue
			}
			id := peerid.MarkFromPeer(dialog.Peer)
			if _, duplicate := seen[id]; duplicate || emptyDialogPeer(dialog.Peer, users, peerChats) {
				continue
			}
			chat := types.ParseChatFromPeer(dialog.Peer, pm)
			if chat == nil {
				continue
			}
			seen[id] = struct{}{}
			page = append(page, chat)
			kept = append(kept, dialog)
		}
		if len(page) == 0 {
			break
		}
		chats = append(chats, page...)
		if len(chats) >= total {
			break
		}
		// The next page continues after the last dialog: by the top message
		// of that dialog, or of the nearest dialog before it that has one.
		offsetID, offsetDate = 0, 0
		for i := len(kept) - 1; i >= 0; i-- {
			if last := top[peerid.MarkFromPeer(kept[i].Peer)]; last != nil {
				offsetID, offsetDate = last.ID, int32(last.Date.Unix())
				break
			}
		}
		offsetPeer, err = resolvePeer(ctx, c.Client, page[len(page)-1].ID)
		if err != nil {
			return nil, fmt.Errorf("resolve offset peer: %w", err)
		}
	}
	return trimListing(chats, total), nil
}

// emptyDialogPeer reports whether a dialog points at a user or chat that the
// servers no longer know.
func emptyDialogPeer(peer tg.PeerClass, users []tg.UserClass, chats []tg.ChatClass) bool {
	id, ok := peerid.RawFromPeer(peer)
	if !ok {
		return false
	}
	switch peer.(type) {
	case *tg.PeerUser:
		for _, u := range users {
			if user, ok := u.(*tg.UserEmpty); ok && user.ID == id {
				return true
			}
		}
	case *tg.PeerChat:
		for _, c := range chats {
			if chat, ok := c.(*tg.ChatEmpty); ok && chat.ID == id {
				return true
			}
		}
	}
	return false
}

// GetAppConfig returns the server-side application configuration used for
// feature flags and UI limits. Pass the previous hash to receive nil when
// unchanged.
func (c *UtilityMethods) GetAppConfig(ctx context.Context, hash int32) (*tg.HelpAppConfig, error) {
	result, err := c.Raw().HelpGetAppConfig(ctx, &tg.HelpGetAppConfigRequest{
		Hash: hash,
	})
	if err != nil {
		return nil, fmt.Errorf("get app config: %w", err)
	}
	switch v := result.(type) {
	case *tg.HelpAppConfig:
		return v, nil
	case *tg.HelpAppConfigNotModified:
		return nil, nil
	default:
		return nil, fmt.Errorf("get app config: unexpected result %T", result)
	}
}
