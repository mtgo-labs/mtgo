package telegram

import (
	"context"
	"fmt"

	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// defaultAddMembersForwardLimit caps how many earlier messages a newly added
// basic-group member can see, matching the server default.
const defaultAddMembersForwardLimit int32 = 100

// AddChatMembers adds users to a group, supergroup, or channel and returns
// the users who could not be added. Basic groups accept one user per request,
// so each user is invited separately there; forwardLimit caps how many
// earlier messages a new basic-group member can see (0 means 100).
func (c *ChatMethods) AddChatMembers(ctx context.Context, chatID int64, userIDs []int64, forwardLimit int) ([]*types.FailedToAddMember, error) {
	c.Log.Debugf("AddChatMembers chat_id=%d users=%d", chatID, len(userIDs))
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}
	if forwardLimit <= 0 {
		forwardLimit = int(defaultAddMembersForwardLimit)
	}
	failed := make([]*types.FailedToAddMember, 0)
	if group, ok := peer.(*tg.InputPeerChat); ok {
		for _, userID := range userIDs {
			user, err := resolveUserID(ctx, c.Client, userID)
			if err != nil {
				return nil, fmt.Errorf("resolve user: %w", err)
			}
			result, err := c.Raw().MessagesAddChatUser(ctx, &tg.MessagesAddChatUserRequest{
				ChatID:   group.ChatID,
				UserID:   user,
				FwdLimit: int32(forwardLimit),
			})
			if err != nil {
				return nil, fmt.Errorf("add chat user: %w", err)
			}
			failed = appendMissingInvitees(failed, result)
		}
		return failed, nil
	}
	channel, ok := peer.(*tg.InputPeerChannel)
	if !ok {
		return nil, fmt.Errorf("add chat members: unsupported peer type %T", peer)
	}
	users := make([]tg.InputUserClass, 0, len(userIDs))
	for _, userID := range userIDs {
		user, err := resolveUserID(ctx, c.Client, userID)
		if err != nil {
			return nil, fmt.Errorf("resolve user: %w", err)
		}
		users = append(users, user)
	}
	result, err := c.Raw().ChannelsInviteToChannel(ctx, &tg.ChannelsInviteToChannelRequest{
		Channel: &tg.InputChannel{ChannelID: channel.ChannelID, AccessHash: channel.AccessHash},
		Users:   users,
	})
	if err != nil {
		return nil, fmt.Errorf("invite to channel: %w", err)
	}
	return appendMissingInvitees(failed, result), nil
}

func appendMissingInvitees(failed []*types.FailedToAddMember, result *tg.MessagesInvitedUsers) []*types.FailedToAddMember {
	for _, invitee := range result.MissingInvitees {
		if parsed := types.ParseFailedToAddMember(invitee); parsed != nil {
			failed = append(failed, parsed)
		}
	}
	return failed
}

// DeleteUserHistory deletes every message a user has sent in a channel or
// supergroup. The boolean reports whether anything was deleted: the server
// accepts the call without error even when the caller lacks the right to
// delete those messages, in which case nothing changes.
func (c *ChatMethods) DeleteUserHistory(ctx context.Context, chatID int64, userID int64) (bool, error) {
	c.Log.Debugf("DeleteUserHistory chat_id=%d user_id=%d", chatID, userID)
	channel, err := resolveChannelID(ctx, c.Client, chatID)
	if err != nil {
		return false, fmt.Errorf("resolve channel: %w", err)
	}
	participant, err := resolvePeer(ctx, c.Client, userID)
	if err != nil {
		return false, fmt.Errorf("resolve user: %w", err)
	}
	result, err := c.Raw().ChannelsDeleteParticipantHistory(ctx, &tg.ChannelsDeleteParticipantHistoryRequest{
		Channel:     channel,
		Participant: participant,
	})
	if err != nil {
		return false, fmt.Errorf("delete participant history: %w", err)
	}
	return result.PTSCount > 0, nil
}

// DeleteAllMessageReactions deletes every reaction a participant left on any
// message of a chat. Exactly one of userID (a user) and actorChatID (a chat
// whose messages carry the reactions) must be given.
func (c *ChatMethods) DeleteAllMessageReactions(ctx context.Context, chatID int64, userID int64, actorChatID int64) error {
	c.Log.Debugf("DeleteAllMessageReactions chat_id=%d", chatID)
	peer, participant, err := resolveReactionParticipant(ctx, c.Client, chatID, userID, actorChatID)
	if err != nil {
		return err
	}
	_, err = c.Raw().MessagesDeleteParticipantReactions(ctx, &tg.MessagesDeleteParticipantReactionsRequest{
		Peer:        peer,
		Participant: participant,
	})
	return err
}

// DeleteMessageReaction deletes the reaction a participant left on one
// message of a chat. Exactly one of userID and actorChatID must be given, as
// in DeleteAllMessageReactions.
func (c *ChatMethods) DeleteMessageReaction(ctx context.Context, chatID int64, messageID int32, userID int64, actorChatID int64) error {
	c.Log.Debugf("DeleteMessageReaction chat_id=%d message_id=%d", chatID, messageID)
	peer, participant, err := resolveReactionParticipant(ctx, c.Client, chatID, userID, actorChatID)
	if err != nil {
		return err
	}
	_, err = c.Raw().MessagesDeleteParticipantReaction(ctx, &tg.MessagesDeleteParticipantReactionRequest{
		Peer:        peer,
		MsgID:       messageID,
		Participant: participant,
	})
	return err
}

// resolveReactionParticipant resolves the chat plus the reacting participant,
// which must be a user when userID is set and a channel when actorChatID is.
func resolveReactionParticipant(ctx context.Context, c *Client, chatID, userID, actorChatID int64) (tg.InputPeerClass, tg.InputPeerClass, error) {
	if (userID == 0) == (actorChatID == 0) {
		return nil, nil, ErrParticipantRequired
	}
	peer, err := resolvePeer(ctx, c, chatID)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve peer: %w", err)
	}
	id := userID
	if actorChatID != 0 {
		id = actorChatID
	}
	participant, err := resolvePeer(ctx, c, id)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve participant: %w", err)
	}
	switch participant.(type) {
	case *tg.InputPeerUser, *tg.InputPeerSelf:
		if actorChatID != 0 {
			return nil, nil, fmt.Errorf("actor chat %d is a user, not a chat", actorChatID)
		}
	case *tg.InputPeerChannel:
		if userID != 0 {
			return nil, nil, fmt.Errorf("user %d is a chat, not a user", userID)
		}
	default:
		return nil, nil, fmt.Errorf("unsupported participant type %T", participant)
	}
	return peer, participant, nil
}

// SetChatMemberTag sets the tag shown next to a regular member's name in a
// group or supergroup; an empty tag removes it. The caller must be an
// administrator with the right to manage tags.
func (c *ChatMethods) SetChatMemberTag(ctx context.Context, chatID int64, userID int64, tag string) error {
	c.Log.Debugf("SetChatMemberTag chat_id=%d user_id=%d", chatID, userID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return fmt.Errorf("resolve peer: %w", err)
	}
	participant, err := resolvePeer(ctx, c.Client, userID)
	if err != nil {
		return fmt.Errorf("resolve user: %w", err)
	}
	_, err = c.Raw().MessagesEditChatParticipantRank(ctx, &tg.MessagesEditChatParticipantRankRequest{
		Peer:        peer,
		Participant: participant,
		Rank:        tag,
	})
	return err
}

// SetChatProtectedContent enables or disables content protection (no
// forwarding and no screenshotting of messages) for any chat, group, or
// channel.
func (c *ChatMethods) SetChatProtectedContent(ctx context.Context, chatID int64, enabled bool) error {
	c.Log.Debugf("SetChatProtectedContent chat_id=%d enabled=%v", chatID, enabled)
	return c.toggleNoForwards(ctx, chatID, enabled, 0)
}

// ProcessChatHasProtectedContentDisableRequest approves or declines a user's
// request, sent as requestMessageID, to lift the content protection of a
// chat: approve disables the protection, declining keeps it.
func (c *ChatMethods) ProcessChatHasProtectedContentDisableRequest(ctx context.Context, chatID int64, requestMessageID int32, approve bool) error {
	c.Log.Debugf("ProcessChatHasProtectedContentDisableRequest chat_id=%d request=%d approve=%v", chatID, requestMessageID, approve)
	return c.toggleNoForwards(ctx, chatID, approve, requestMessageID)
}

func (c *ChatMethods) toggleNoForwards(ctx context.Context, chatID int64, enabled bool, requestMessageID int32) error {
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return fmt.Errorf("resolve peer: %w", err)
	}
	_, err = c.Raw().MessagesToggleNoForwards(ctx, &tg.MessagesToggleNoForwardsRequest{
		Peer:         peer,
		Enabled:      enabled,
		RequestMsgID: requestMessageID,
	})
	return err
}

// ToggleJoinToSend enables or disables guest users' ability to send messages
// in a supergroup without joining it.
func (c *ChatMethods) ToggleJoinToSend(ctx context.Context, chatID int64, enabled bool) error {
	c.Log.Debugf("ToggleJoinToSend chat_id=%d enabled=%v", chatID, enabled)
	channel, err := resolveChannelID(ctx, c.Client, chatID)
	if err != nil {
		return fmt.Errorf("resolve channel: %w", err)
	}
	_, err = c.Raw().ChannelsToggleJoinToSend(ctx, &tg.ChannelsToggleJoinToSendRequest{
		Channel: channel,
		Enabled: enabled,
	})
	return err
}
