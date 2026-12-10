package telegram

import (
	"context"
	"fmt"

	"github.com/mtgo-labs/mtgo/internal/peerid"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// savedDialogsPageSize is the server's page limit for messages.getSavedDialogs.
const savedDialogsPageSize = 100

// GetDirectMessagesTopics returns the topics of a channel's direct-messages
// group, newest first, fetching as many pages as needed to reach the limit (0
// returns every topic). excludePinned skips pinned topics.
func (c *ChatMethods) GetDirectMessagesTopics(ctx context.Context, chatID int64, limit int, excludePinned bool) ([]*types.DirectMessagesTopic, error) {
	c.Log.Debugf("GetDirectMessagesTopics chat_id=%d limit=%d", chatID, limit)
	parent, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}
	total := listingTotal(limit)
	size := int32(pageLimit(total, savedDialogsPageSize))
	offsetID, offsetDate := int32(0), int32(0)
	offsetPeer := tg.InputPeerClass(&tg.InputPeerEmpty{})
	topics := make([]*types.DirectMessagesTopic, 0)
	for {
		result, err := c.Raw().MessagesGetSavedDialogs(ctx, &tg.MessagesGetSavedDialogsRequest{
			ParentPeer:    parent,
			ExcludePinned: excludePinned,
			OffsetID:      offsetID,
			OffsetDate:    offsetDate,
			OffsetPeer:    offsetPeer,
			Limit:         size,
		})
		if err != nil {
			return nil, fmt.Errorf("get saved dialogs: %w", err)
		}
		page, err := savedDialogsPageOf(result)
		if err != nil {
			return nil, err
		}
		found := parseDirectMessagesTopics(page)
		if len(found) == 0 {
			break
		}
		topics = append(topics, found...)
		if len(topics) >= total {
			break
		}
		// The next page starts right after the last topic of this one.
		cursor, ok := topicCursorAfter(page)
		if !ok {
			break
		}
		offsetID, offsetDate = cursor.id, cursor.date
		offsetPeer = cursor.peer
		if offsetPeer == nil {
			peer, err := resolvePeer(ctx, c.Client, cursor.peerID)
			if err != nil {
				return nil, fmt.Errorf("resolve topic peer: %w", err)
			}
			offsetPeer = peer
		}
	}
	return trimListing(topics, total), nil
}

// topicCursor is the offset that makes the next messages.getSavedDialogs page
// start after a given topic.
type topicCursor struct {
	id     int32
	date   int32
	peerID int64
	peer   tg.InputPeerClass
}

// topicCursorAfter returns the cursor following the last topic of a page.
func topicCursorAfter(page *savedDialogsPage) (topicCursor, bool) {
	var last *tg.MonoForumDialog
	for _, raw := range page.Dialogs {
		if dialog, ok := raw.(*tg.MonoForumDialog); ok {
			last = dialog
		}
	}
	if last == nil {
		return topicCursor{}, false
	}
	cursor := topicCursor{id: last.TopMessage}
	for _, raw := range page.Messages {
		if msg, ok := raw.(*tg.Message); ok && msg.ID == last.TopMessage {
			cursor.date = int32(msg.Date)
		}
	}
	switch peer := last.Peer.(type) {
	case *tg.PeerUser:
		cursor.peerID = peer.UserID
		for _, raw := range page.Users {
			if user, ok := raw.(*tg.User); ok && user.ID == peer.UserID {
				cursor.peer = &tg.InputPeerUser{UserID: user.ID, AccessHash: user.AccessHash}
			}
		}
	case *tg.PeerChat:
		cursor.peerID = peerid.MarkChat(peer.ChatID)
		cursor.peer = &tg.InputPeerChat{ChatID: peer.ChatID}
	case *tg.PeerChannel:
		cursor.peerID = peerid.MarkChannel(peer.ChannelID)
	}
	return cursor, true
}

// GetDirectMessagesTopicsByID returns the topics of a channel's
// direct-messages group with the given user IDs.
func (c *ChatMethods) GetDirectMessagesTopicsByID(ctx context.Context, chatID int64, topicIDs []int64) ([]*types.DirectMessagesTopic, error) {
	c.Log.Debugf("GetDirectMessagesTopicsByID chat_id=%d topics=%d", chatID, len(topicIDs))
	parent, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}
	ids := make([]tg.InputPeerClass, 0, len(topicIDs))
	for _, id := range topicIDs {
		peer, err := resolvePeer(ctx, c.Client, id)
		if err != nil {
			return nil, fmt.Errorf("resolve topic: %w", err)
		}
		ids = append(ids, peer)
	}
	result, err := c.Raw().MessagesGetSavedDialogsByID(ctx, &tg.MessagesGetSavedDialogsByIDRequest{
		ParentPeer: parent,
		Ids:        ids,
	})
	if err != nil {
		return nil, fmt.Errorf("get saved dialogs by id: %w", err)
	}
	page, err := savedDialogsPageOf(result)
	if err != nil {
		return nil, err
	}
	return parseDirectMessagesTopics(page), nil
}

// savedDialogsPage is the payload shared by every messages.SavedDialogs result.
type savedDialogsPage struct {
	Dialogs  []tg.SavedDialogClass
	Messages []tg.MessageClass
	Chats    []tg.ChatClass
	Users    []tg.UserClass
}

func savedDialogsPageOf(result tg.SavedDialogsClass) (*savedDialogsPage, error) {
	switch v := result.(type) {
	case *tg.MessagesSavedDialogs:
		return &savedDialogsPage{v.Dialogs, v.Messages, v.Chats, v.Users}, nil
	case *tg.MessagesSavedDialogsSlice:
		return &savedDialogsPage{v.Dialogs, v.Messages, v.Chats, v.Users}, nil
	case *tg.MessagesSavedDialogsNotModified:
		return &savedDialogsPage{}, nil
	default:
		return nil, fmt.Errorf("unexpected saved dialogs type %T", result)
	}
}

func parseDirectMessagesTopics(page *savedDialogsPage) []*types.DirectMessagesTopic {
	pm := types.NewPeerMapFromClasses(page.Users, page.Chats)
	top := make(map[int32]*types.Message, len(page.Messages))
	for _, raw := range page.Messages {
		if msg, ok := raw.(*tg.Message); ok {
			if parsed := types.ParseMessage(raw, pm); parsed != nil {
				top[msg.ID] = parsed
			}
		}
	}
	users := make(map[int64]*tg.User, len(page.Users))
	for _, raw := range page.Users {
		if user, ok := raw.(*tg.User); ok {
			users[user.ID] = user
		}
	}
	var topics []*types.DirectMessagesTopic
	for _, raw := range page.Dialogs {
		dialog, ok := raw.(*tg.MonoForumDialog)
		if !ok {
			// A plain saved dialog is a Saved Messages tab, not a topic.
			continue
		}
		topic := &types.DirectMessagesTopic{
			PeerID:                  types.GetPeerID(dialog.Peer),
			TopMessage:              top[dialog.TopMessage],
			ReadInboxMaxID:          dialog.ReadInboxMaxID,
			ReadOutboxMaxID:         dialog.ReadOutboxMaxID,
			UnreadCount:             dialog.UnreadCount,
			UnreadReactionsCount:    dialog.UnreadReactionsCount,
			LastReadInboxMessageID:  dialog.ReadInboxMaxID,
			LastReadOutboxMessageID: dialog.ReadOutboxMaxID,
		}
		if user, ok := dialog.Peer.(*tg.PeerUser); ok {
			if raw := users[user.UserID]; raw != nil {
				topic.User = types.ParseUser(raw)
			}
		}
		topics = append(topics, topic)
	}
	return topics
}
