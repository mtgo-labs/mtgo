package telegram

import (
	"context"
	"fmt"
	"time"

	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

func (c *ChatMethods) CreateForumTopic(ctx context.Context, chatID int64, title string, iconColor *int32, iconEmojiID *int64) (*types.ForumTopic, error) {
	c.Log.Debugf("CreateForumTopic chat_id=%d title=%s", chatID, title)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}

	rpc := c.Raw()
	var iconColorValue int32
	if iconColor != nil {
		iconColorValue = *iconColor
	}
	var iconEmojiIDValue int64
	if iconEmojiID != nil {
		iconEmojiIDValue = *iconEmojiID
	}
	result, err := rpc.MessagesCreateForumTopic(ctx, &tg.MessagesCreateForumTopicRequest{
		Peer:        peer,
		Title:       title,
		IconColor:   iconColorValue,
		IconEmojiID: iconEmojiIDValue,
		RandomID:    c.RandomID(),
	})
	if err != nil {
		return nil, fmt.Errorf("create forum topic: %w", err)
	}

	return extractForumTopicFromUpdates(result)
}

func (c *ChatMethods) EditForumTopic(ctx context.Context, chatID int64, topicID int32, title *string, iconEmojiID *int64) error {
	c.Log.Debugf("EditForumTopic chat_id=%d topic_id=%d", chatID, topicID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return fmt.Errorf("resolve peer: %w", err)
	}

	rpc := c.Raw()
	var titleValue string
	if title != nil {
		titleValue = *title
	}
	var iconEmojiIDValue int64
	if iconEmojiID != nil {
		iconEmojiIDValue = *iconEmojiID
	}
	_, err = rpc.MessagesEditForumTopic(ctx, &tg.MessagesEditForumTopicRequest{
		Peer:        peer,
		TopicID:     topicID,
		Title:       titleValue,
		IconEmojiID: iconEmojiIDValue,
	})
	return err
}

func (c *ChatMethods) CloseForumTopic(ctx context.Context, chatID int64, topicID int32) error {
	c.Log.Debugf("CloseForumTopic chat_id=%d topic_id=%d", chatID, topicID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return fmt.Errorf("resolve peer: %w", err)
	}

	rpc := c.Raw()
	_, err = rpc.MessagesEditForumTopic(ctx, &tg.MessagesEditForumTopicRequest{
		Peer:    peer,
		TopicID: topicID,
		Closed:  true,
	})
	return err
}

func (c *ChatMethods) ReopenForumTopic(ctx context.Context, chatID int64, topicID int32) error {
	c.Log.Debugf("ReopenForumTopic chat_id=%d topic_id=%d", chatID, topicID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return fmt.Errorf("resolve peer: %w", err)
	}

	rpc := c.Raw()
	req := &tg.MessagesEditForumTopicRequest{
		Peer:    peer,
		TopicID: topicID,
		Closed:  false,
	}
	req.Flags.Set(2)
	_, err = rpc.MessagesEditForumTopic(ctx, req)
	return err
}

func (c *ChatMethods) DeleteForumTopic(ctx context.Context, chatID int64, topicID int32) error {
	c.Log.Debugf("DeleteForumTopic chat_id=%d topic_id=%d", chatID, topicID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return fmt.Errorf("resolve peer: %w", err)
	}

	rpc := c.Raw()
	_, err = rpc.MessagesDeleteTopicHistory(ctx, &tg.MessagesDeleteTopicHistoryRequest{
		Peer:     peer,
		TopMsgID: topicID,
	})
	return err
}

// GetForumTopics returns the topics of a forum, newest first, fetching as
// many pages as needed to reach the limit (0 returns every topic).
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - chatID: identifier of the forum channel
//   - query: text to search for in the topic titles; empty returns every topic
//   - limit: maximum number of topics to return; 0 returns every topic
//   - offsetDate: Unix timestamp of the first topic to start from; use 0 to
//     start from the most recent one
//   - offsetTopic: ID of the first topic to start from; use 0 to start from
//     the most recent one
//   - opts: optional ID of the top message of the first topic to start from
//
// Returns the topics on success.
//
// Returns an error if:
//   - the peer cannot be resolved
//   - an RPC call fails
func (c *ChatMethods) GetForumTopics(ctx context.Context, chatID int64, query string, limit int, offsetDate int32, offsetTopic int32, opts ...*params.GetForumTopics) ([]*types.ForumTopic, error) {
	c.Log.Debugf("GetForumTopics chat_id=%d limit=%d", chatID, limit)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}
	opt := params.GetOptDef(&params.GetForumTopics{}, opts...)

	total := listingTotal(limit)
	size := int32(pageLimit(total, forumTopicsPageSize))
	offsetID := opt.OffsetID
	topics := make([]*types.ForumTopic, 0)
	for {
		result, err := c.Raw().MessagesGetForumTopics(ctx, &tg.MessagesGetForumTopicsRequest{
			Peer:        peer,
			Q:           query,
			OffsetDate:  offsetDate,
			OffsetID:    offsetID,
			OffsetTopic: offsetTopic,
			Limit:       size,
		})
		if err != nil {
			return nil, fmt.Errorf("get forum topics: %w", err)
		}
		pm := types.NewPeerMapFromClasses(result.Users, result.Chats)
		messages := make(map[int32]*types.Message, len(result.Messages))
		for _, message := range result.Messages {
			if _, empty := message.(*tg.MessageEmpty); empty {
				continue
			}
			if parsed := types.ParseMessage(message, pm); parsed != nil {
				parsed.SetBinder(c)
				messages[parsed.ID] = parsed
			}
		}
		page := make([]*types.ForumTopic, 0, len(result.Topics))
		for _, t := range result.Topics {
			topic := types.ParseForumTopic(t, pm)
			if topic == nil {
				continue
			}
			// The top message is the parsed message when the page carries it.
			if topic.TopMessage != nil {
				if top := messages[topic.TopMessage.ID]; top != nil {
					topic.TopMessage = top
				}
			}
			page = append(page, topic)
		}
		if len(page) == 0 {
			break
		}
		topics = append(topics, page...)
		if len(topics) >= total {
			break
		}
		// The next page starts right after the last topic of this one.
		last := page[len(page)-1]
		offsetTopic = last.ID
		offsetID, offsetDate = 0, 0
		if last.TopMessage != nil {
			offsetID = last.TopMessage.ID
			// A top message the page does not carry (it was deleted) leaves the
			// topic with a bare stub: the topic's own date orders it instead.
			if last.TopMessage.Date.IsZero() {
				offsetDate = int32(last.Date.Unix())
			} else {
				offsetDate = int32(last.TopMessage.Date.Unix())
			}
		}
	}
	return trimListing(topics, total), nil
}

func extractForumTopicFromUpdates(result tg.UpdatesClass) (*types.ForumTopic, error) {
	switch v := result.(type) {
	case *tg.Updates:
		for _, u := range v.Updates {
			if upd, ok := u.(*tg.UpdateNewChannelMessage); ok {
				if msg, ok := upd.Message.(*tg.MessageService); ok && msg.Action != nil {
					if action, ok := msg.Action.(*tg.MessageActionTopicCreate); ok {
						return &types.ForumTopic{
							ID:        msg.ID,
							Date:      time.Unix(int64(msg.Date), 0),
							Title:     action.Title,
							IconColor: action.IconColor,
						}, nil
					}
				}
			}
		}
		return nil, ErrForumTopicNotFound
	default:
		return nil, fmt.Errorf("unexpected updates type %T", result)
	}
}
