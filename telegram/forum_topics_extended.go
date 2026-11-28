package telegram

import (
	"context"
	"fmt"

	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// generalForumTopicID is the topic ID of the "General" topic every forum has.
const generalForumTopicID int32 = 1

// ToggleForumTopics enables or disables the forum (topics) layout of a
// supergroup. hasTabs switches to the tabbed forum UI instead of the list
// one, and hasSidebar shows topics in the sidebar.
func (c *ChatMethods) ToggleForumTopics(ctx context.Context, chatID int64, enabled bool, hasTabs bool, hasSidebar bool) error {
	c.Log.Debugf("ToggleForumTopics chat_id=%d enabled=%v", chatID, enabled)
	channel, err := resolveChannelID(ctx, c.Client, chatID)
	if err != nil {
		return fmt.Errorf("resolve channel: %w", err)
	}
	_, err = c.Raw().ChannelsToggleForum(ctx, &tg.ChannelsToggleForumRequest{
		Channel: channel,
		Enabled: enabled,
		Tabs:    hasTabs,
		Sidebar: hasSidebar,
	})
	return err
}

// PinForumTopic pins a forum topic so it stays at the top of the topic list.
func (c *ChatMethods) PinForumTopic(ctx context.Context, chatID int64, topicID int32) error {
	c.Log.Debugf("PinForumTopic chat_id=%d topic_id=%d", chatID, topicID)
	return c.updatePinnedForumTopic(ctx, chatID, topicID, true)
}

// UnpinForumTopic unpins a previously pinned forum topic.
func (c *ChatMethods) UnpinForumTopic(ctx context.Context, chatID int64, topicID int32) error {
	c.Log.Debugf("UnpinForumTopic chat_id=%d topic_id=%d", chatID, topicID)
	return c.updatePinnedForumTopic(ctx, chatID, topicID, false)
}

func (c *ChatMethods) updatePinnedForumTopic(ctx context.Context, chatID int64, topicID int32, pinned bool) error {
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return fmt.Errorf("resolve peer: %w", err)
	}
	_, err = c.Raw().MessagesUpdatePinnedForumTopic(ctx, &tg.MessagesUpdatePinnedForumTopicRequest{
		Peer:    peer,
		TopicID: topicID,
		Pinned:  pinned,
	})
	return err
}

// UnpinAllForumTopicMessages unpins every pinned message of a forum topic.
func (c *ChatMethods) UnpinAllForumTopicMessages(ctx context.Context, chatID int64, topicID int32) error {
	c.Log.Debugf("UnpinAllForumTopicMessages chat_id=%d topic_id=%d", chatID, topicID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return fmt.Errorf("resolve peer: %w", err)
	}
	_, err = c.Raw().MessagesUnpinAllMessages(ctx, &tg.MessagesUnpinAllMessagesRequest{
		Peer:     peer,
		TopMsgID: topicID,
	})
	return err
}

// UnpinAllGeneralForumTopicMessages unpins every pinned message of the
// "General" topic of a forum.
func (c *ChatMethods) UnpinAllGeneralForumTopicMessages(ctx context.Context, chatID int64) error {
	return c.UnpinAllForumTopicMessages(ctx, chatID, generalForumTopicID)
}

// HideGeneralForumTopic hides the "General" topic of a forum.
func (c *ChatMethods) HideGeneralForumTopic(ctx context.Context, chatID int64) error {
	c.Log.Debugf("HideGeneralForumTopic chat_id=%d", chatID)
	return c.setGeneralForumTopicHidden(ctx, chatID, true)
}

// UnhideGeneralForumTopic shows the "General" topic of a forum again.
func (c *ChatMethods) UnhideGeneralForumTopic(ctx context.Context, chatID int64) error {
	c.Log.Debugf("UnhideGeneralForumTopic chat_id=%d", chatID)
	return c.setGeneralForumTopicHidden(ctx, chatID, false)
}

func (c *ChatMethods) setGeneralForumTopicHidden(ctx context.Context, chatID int64, hidden bool) error {
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return fmt.Errorf("resolve peer: %w", err)
	}
	req := &tg.MessagesEditForumTopicRequest{
		Peer:    peer,
		TopicID: generalForumTopicID,
		Hidden:  hidden,
	}
	// hidden is a conditional Bool, so the flag must be set for false too.
	req.Flags.Set(3)
	_, err = c.Raw().MessagesEditForumTopic(ctx, req)
	return err
}

// GetForumTopicsByID returns the forum topics with the given topic IDs.
func (c *ChatMethods) GetForumTopicsByID(ctx context.Context, chatID int64, topicIDs []int32) ([]*types.ForumTopic, error) {
	c.Log.Debugf("GetForumTopicsByID chat_id=%d topics=%v", chatID, topicIDs)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}
	result, err := c.Raw().MessagesGetForumTopicsByID(ctx, &tg.MessagesGetForumTopicsByIDRequest{
		Peer:   peer,
		Topics: topicIDs,
	})
	if err != nil {
		return nil, fmt.Errorf("get forum topics by id: %w", err)
	}
	topics := make([]*types.ForumTopic, 0, len(result.Topics))
	for _, topic := range result.Topics {
		if parsed := types.ParseForumTopic(topic); parsed != nil {
			topics = append(topics, parsed)
		}
	}
	return topics, nil
}
