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

// GetBlockedMessageSenders returns the users the logged-in user blocked from
// messaging them, or the users blocked from their stories when
// myStoriesFrom is set. A limit of 0 fetches 100.
func (c *UserMethods) GetBlockedMessageSenders(ctx context.Context, myStoriesFrom bool, offset int, limit int) ([]*types.Chat, error) {
	c.Log.Debugf("GetBlockedMessageSenders stories=%v", myStoriesFrom)
	if limit <= 0 {
		limit = 100
	}
	result, err := c.Raw().ContactsGetBlocked(ctx, &tg.ContactsGetBlockedRequest{
		Offset:        int32(offset),
		Limit:         int32(limit),
		MyStoriesFrom: myStoriesFrom,
	})
	if err != nil {
		return nil, fmt.Errorf("get blocked: %w", err)
	}
	var blocked []*tg.PeerBlocked
	var rawUsers []tg.UserClass
	var rawChats []tg.ChatClass
	switch list := result.(type) {
	case *tg.ContactsBlocked:
		blocked, rawUsers, rawChats = list.Blocked, list.Users, list.Chats
	case *tg.ContactsBlockedSlice:
		blocked, rawUsers, rawChats = list.Blocked, list.Users, list.Chats
	default:
		return nil, fmt.Errorf("get blocked: unexpected result %T", result)
	}
	pm := types.NewPeerMapFromClasses(rawUsers, rawChats)
	senders := make([]*types.Chat, 0, len(blocked))
	for _, entry := range blocked {
		if parsed := types.ParseChatFromPeer(entry.PeerID, pm); parsed != nil {
			senders = append(senders, parsed)
		}
	}
	return senders, nil
}

// ResetSessions terminates every other active session of the logged-in user.
func (c *AuthMethods) ResetSessions(ctx context.Context) error {
	c.Log.Debugf("ResetSessions")
	_, err := c.Raw().AuthResetAuthorizations(ctx)
	return err
}
