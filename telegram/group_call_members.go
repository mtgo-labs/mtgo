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
// stream of a chat, fetching as many pages as needed to reach the limit (0
// returns every participant).
func (c *PhoneMethods) GetCallMembers(ctx context.Context, chatID int64, limit int) ([]*types.GroupCallMember, error) {
	c.Log.Debugf("GetCallMembers chat_id=%d limit=%d", chatID, limit)
	call, err := c.GetActiveCall(ctx, chatID)
	if err != nil {
		return nil, err
	}
	total := absListingTotal(limit)
	size := int32(pageLimit(total, groupParticipantsPageSize))
	members := make([]*types.GroupCallMember, 0)
	for offset := ""; ; {
		page, err := c.Raw().PhoneGetGroupParticipants(ctx, &tg.PhoneGetGroupParticipantsRequest{
			Call:    call,
			Ids:     []tg.InputPeerClass{},
			Sources: []int32{},
			Offset:  offset,
			Limit:   size,
		})
		if err != nil {
			return nil, fmt.Errorf("get group participants: %w", err)
		}
		found := make([]*types.GroupCallMember, 0, len(page.Participants))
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
			found = append(found, member)
		}
		if len(found) == 0 {
			break
		}
		members = append(members, found...)
		if len(members) >= total || page.NextOffset == "" {
			break
		}
		offset = page.NextOffset
	}
	return trimListing(members, total), nil
}
