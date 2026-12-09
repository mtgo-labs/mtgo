package telegram

import (
	"context"
	"fmt"

	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

func (c *MessageMethods) GetDiscussionMessage(ctx context.Context, chatID int64, messageID int32) (*types.Message, error) {
	c.Log.Debugf("GetDiscussionMessage chat_id=%d msg_id=%d", chatID, messageID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}

	rpc := c.Raw()
	result, err := rpc.MessagesGetDiscussionMessage(ctx, &tg.MessagesGetDiscussionMessageRequest{
		Peer:  peer,
		MsgID: messageID,
	})
	if err != nil {
		return nil, fmt.Errorf("get discussion message: %w", err)
	}

	if len(result.Messages) == 0 {
		return nil, nil
	}
	pm := types.NewPeerMapFromClasses(result.Users, result.Chats)
	m := types.ParseMessage(result.Messages[0], pm)
	if m != nil {
		m.SetBinder(c)
	}
	return m, nil
}

// GetDiscussionReplies returns the replies to a discussion post, fetching as
// many pages as needed to reach the limit (0 returns every reply). Use
// offsetID to start the listing from a specific reply.
func (c *MessageMethods) GetDiscussionReplies(ctx context.Context, chatID int64, messageID int32, limit int, offsetID int32) ([]*types.Message, error) {
	c.Log.Debugf("GetDiscussionReplies chat_id=%d msg_id=%d limit=%d", chatID, messageID, limit)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}

	total := listingTotal(limit)
	size := int32(pageLimit(total, chatHistoryPageSize))
	messages := make([]*types.Message, 0)
	for {
		result, err := c.Raw().MessagesGetReplies(ctx, &tg.MessagesGetRepliesRequest{
			Peer:      peer,
			MsgID:     messageID,
			OffsetID:  offsetID,
			AddOffset: int32(len(messages)),
			Limit:     size,
		})
		if err != nil {
			return nil, fmt.Errorf("get replies: %w", err)
		}
		page, err := extractMessagesFromMessagesClass(result, c)
		if err != nil {
			return nil, err
		}
		if len(page) == 0 {
			return messages, nil
		}
		messages = append(messages, page...)
		if len(messages) >= total {
			break
		}
	}
	return trimListing(messages, total), nil
}

func (c *MessageMethods) GetDiscussionRepliesCount(ctx context.Context, chatID int64, messageID int32) (int, error) {
	c.Log.Debugf("GetDiscussionRepliesCount chat_id=%d msg_id=%d", chatID, messageID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return 0, fmt.Errorf("resolve peer: %w", err)
	}

	rpc := c.Raw()
	result, err := rpc.MessagesGetReplies(ctx, &tg.MessagesGetRepliesRequest{
		Peer:  peer,
		MsgID: messageID,
		Limit: 1,
	})
	if err != nil {
		return 0, err
	}
	count, err := extractMessagesCount(result)
	if err != nil {
		return 0, err
	}
	return int(count), nil
}

func (c *MessageMethods) SendMessageDraft(ctx context.Context, chatID int64, text string, opts ...*params.SendMessage) (*types.Message, error) {
	c.Log.Debugf("SendMessageDraft chat_id=%d", chatID)
	opt := params.GetOptDef(&params.SendMessage{}, opts...)
	opt.ClearDraft = true
	return c.SendMessage(ctx, chatID, text, opt)
}
