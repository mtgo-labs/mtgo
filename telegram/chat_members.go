package telegram

import (
	"context"
	"fmt"

	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// basicGroupMembers returns every member of a basic group, which is listed
// in full by its full information.
func (c *ChatMethods) basicGroupMembers(ctx context.Context, chatID int64) ([]*types.ChatMember, error) {
	result, err := c.Raw().MessagesGetFullChat(ctx, &tg.MessagesGetFullChatRequest{ChatID: chatID})
	if err != nil {
		return nil, fmt.Errorf("get full chat: %w", err)
	}
	members := make([]*types.ChatMember, 0)
	full, ok := result.(*tg.MessagesChatFull)
	if !ok {
		return members, nil
	}
	chatFull, ok := full.FullChat.(*tg.ChatFull)
	if !ok || chatFull.Participants == nil {
		return members, nil
	}
	participants, ok := chatFull.Participants.(*tg.ChatParticipants)
	if !ok {
		return members, nil
	}
	users := make(map[int64]tg.UserClass, len(full.Users))
	for _, u := range full.Users {
		if user, ok := u.(*tg.User); ok {
			users[user.ID] = u
		}
	}
	for _, participant := range participants.Participants {
		if member := types.ParseChatParticipant(participant, users); member != nil {
			members = append(members, member)
		}
	}
	return members, nil
}

// channelMembers converts one page of channel participants into chat members.
func channelMembers(result *tg.ChannelsChannelParticipants) []*types.ChatMember {
	users := make(map[int64]tg.UserClass, len(result.Users))
	for _, u := range result.Users {
		if user, ok := u.(*tg.User); ok && user != nil {
			users[user.ID] = u
		}
	}
	members := make([]*types.ChatMember, 0, len(result.Participants))
	for _, participant := range result.Participants {
		if member := types.ParseChannelParticipant(participant, users); member != nil {
			members = append(members, member)
		}
	}
	return members
}
