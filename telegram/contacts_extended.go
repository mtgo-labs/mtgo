package telegram

import (
	"context"
	"fmt"

	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// GetContactsCount returns how many contacts the logged-in user has saved.
func (c *ContactsMethods) GetContactsCount(ctx context.Context) (int32, error) {
	c.Log.Debugf("GetContactsCount")
	result, err := c.Raw().ContactsGetContacts(ctx, &tg.ContactsGetContactsRequest{})
	if err != nil {
		return 0, fmt.Errorf("get contacts: %w", err)
	}
	switch contacts := result.(type) {
	case *tg.ContactsContacts:
		return int32(len(contacts.Contacts)), nil
	case *tg.ContactsContactsNotModified:
		return 0, nil
	default:
		return 0, fmt.Errorf("get contacts: unexpected result %T", result)
	}
}

// ImportContacts adds phone contacts to the logged-in user's contact list and
// returns which of them were imported, which are on Telegram, and which the
// server asked to retry.
func (c *ContactsMethods) ImportContacts(ctx context.Context, contacts []*tg.InputPhoneContact) (*tg.ContactsImportedContacts, error) {
	c.Log.Debugf("ImportContacts contacts=%d", len(contacts))
	if len(contacts) == 0 {
		return nil, ErrContactsRequired
	}
	result, err := c.Raw().ContactsImportContacts(ctx, &tg.ContactsImportContactsRequest{
		Contacts: contacts,
	})
	if err != nil {
		return nil, fmt.Errorf("import contacts: %w", err)
	}
	return result, nil
}

// GetBlockedMessageSenders returns the blocked peers, most recently blocked
// first, fetching as many pages as needed to reach the limit (0 returns every
// blocked peer).
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - myStoriesFrom: return the peers blocked from the stories of the account
//     instead of the peers blocked from messaging it
//   - offset: number of blocked peers to skip before the listing starts
//   - limit: maximum number of peers to return; 0 returns every blocked peer
//
// Returns the blocked peers as chats on success.
//
// Returns an error if:
//   - an RPC call fails
func (c *UserMethods) GetBlockedMessageSenders(ctx context.Context, myStoriesFrom bool, offset int, limit int) ([]*types.Chat, error) {
	c.Log.Debugf("GetBlockedMessageSenders stories=%v limit=%d", myStoriesFrom, limit)
	total := absListingTotal(limit)
	size := int32(pageLimit(total, blockedPageSize))
	senders := make([]*types.Chat, 0)
	for skipped := int32(offset); ; {
		result, err := c.Raw().ContactsGetBlocked(ctx, &tg.ContactsGetBlockedRequest{
			Offset:        skipped,
			Limit:         size,
			MyStoriesFrom: myStoriesFrom,
		})
		if err != nil {
			return nil, fmt.Errorf("get blocked: %w", err)
		}
		var blocked []*tg.PeerBlocked
		var users []tg.UserClass
		var chats []tg.ChatClass
		switch list := result.(type) {
		case *tg.ContactsBlocked:
			blocked, users, chats = list.Blocked, list.Users, list.Chats
		case *tg.ContactsBlockedSlice:
			blocked, users, chats = list.Blocked, list.Users, list.Chats
		default:
			return nil, fmt.Errorf("get blocked: unexpected result %T", result)
		}
		if len(blocked) == 0 {
			break
		}
		pm := types.NewPeerMapFromClasses(users, chats)
		for _, entry := range blocked {
			if parsed := types.ParseChatFromPeer(entry.PeerID, pm); parsed != nil {
				senders = append(senders, parsed)
			}
		}
		if len(senders) >= total {
			break
		}
		skipped += int32(len(blocked))
	}
	return trimListing(senders, total), nil
}

// ResetSessions terminates every other active session of the logged-in user.
func (c *AuthMethods) ResetSessions(ctx context.Context) error {
	c.Log.Debugf("ResetSessions")
	_, err := c.Raw().AuthResetAuthorizations(ctx)
	return err
}
