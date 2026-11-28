package telegram

import (
	"context"
	"fmt"

	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// groupParticipantsPageSize is the server's page limit for phone.getGroupParticipants.
const groupParticipantsPageSize = 20

// GetCallMembers returns the participants of the active group call or live
// stream of a chat. A limit of 0 fetches every participant.
func (c *PhoneMethods) GetCallMembers(ctx context.Context, chatID int64, limit int) ([]*types.GroupCallMember, error) {
	c.Log.Debugf("GetCallMembers chat_id=%d limit=%d", chatID, limit)
	call, err := c.GetActiveCall(ctx, chatID)
	if err != nil {
		return nil, err
	}
	total := limit
	if total <= 0 {
		total = int(^uint(0) >> 1)
	}
	req := &tg.PhoneGetGroupParticipantsRequest{
		Call:    call,
		Ids:     []tg.InputPeerClass{},
		Sources: []int32{},
		Limit:   int32(min(groupParticipantsPageSize, total)),
	}
	var members []*types.GroupCallMember
	for len(members) < total {
		page, err := c.Raw().PhoneGetGroupParticipants(ctx, req)
		if err != nil {
			return nil, fmt.Errorf("get group participants: %w", err)
		}
		// The parser has no access to the page's users and chats, so the
		// member's chat is rebuilt from them.
		chats := types.NewPeerMapFromClasses(page.Users, page.Chats)
		for _, participant := range page.Participants {
			member := types.ParseGroupCallMember(participant)
			if member == nil {
				continue
			}
			if participant.Peer != nil {
				if chat := types.ParseChatFromPeer(participant.Peer, chats); chat != nil {
					member.Chat = chat
				}
			}
			members = append(members, member)
			if len(members) == total {
				return members, nil
			}
		}
		if page.NextOffset == "" {
			break
		}
		req.Offset = page.NextOffset
	}
	return members, nil
}
