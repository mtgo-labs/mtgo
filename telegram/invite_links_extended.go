package telegram

import (
	"context"
	"fmt"
	"time"

	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// ApproveAllChatJoinRequests approves every pending join request of a chat,
// or only those sent through inviteLink when it is given.
func (c *InviteLinkMethods) ApproveAllChatJoinRequests(ctx context.Context, chatID int64, inviteLink string) error {
	c.Log.Debugf("ApproveAllChatJoinRequests chat_id=%d", chatID)
	return c.hideAllChatJoinRequests(ctx, chatID, true, inviteLink)
}

// DeclineAllChatJoinRequests declines every pending join request of a chat,
// or only those sent through inviteLink when it is given.
func (c *InviteLinkMethods) DeclineAllChatJoinRequests(ctx context.Context, chatID int64, inviteLink string) error {
	c.Log.Debugf("DeclineAllChatJoinRequests chat_id=%d", chatID)
	return c.hideAllChatJoinRequests(ctx, chatID, false, inviteLink)
}

func (c *InviteLinkMethods) hideAllChatJoinRequests(ctx context.Context, chatID int64, approved bool, inviteLink string) error {
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return fmt.Errorf("resolve peer: %w", err)
	}
	_, err = c.Raw().MessagesHideAllChatJoinRequests(ctx, &tg.MessagesHideAllChatJoinRequestsRequest{
		Approved: approved,
		Peer:     peer,
		Link:     inviteLink,
	})
	return err
}

// DeleteChatAdminInviteLinks deletes every revoked invite link an
// administrator of the chat ever created.
func (c *InviteLinkMethods) DeleteChatAdminInviteLinks(ctx context.Context, chatID int64, adminID int64) error {
	c.Log.Debugf("DeleteChatAdminInviteLinks chat_id=%d admin_id=%d", chatID, adminID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return fmt.Errorf("resolve peer: %w", err)
	}
	admin, err := resolveUserID(ctx, c.Client, adminID)
	if err != nil {
		return fmt.Errorf("resolve admin: %w", err)
	}
	_, err = c.Raw().MessagesDeleteRevokedExportedChatInvites(ctx, &tg.MessagesDeleteRevokedExportedChatInvitesRequest{
		Peer:    peer,
		AdminID: admin,
	})
	return err
}

// GetChatAdminsWithInviteLinks returns every administrator of the chat who
// created invite links, with how many active and revoked links each has.
func (c *InviteLinkMethods) GetChatAdminsWithInviteLinks(ctx context.Context, chatID int64) ([]*types.ChatAdminWithInviteLinks, error) {
	c.Log.Debugf("GetChatAdminsWithInviteLinks chat_id=%d", chatID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}
	result, err := c.Raw().MessagesGetAdminsWithInvites(ctx, &tg.MessagesGetAdminsWithInvitesRequest{
		Peer: peer,
	})
	if err != nil {
		return nil, fmt.Errorf("get admins with invites: %w", err)
	}
	users := rawUserMap(result.Users)
	admins := make([]*types.ChatAdminWithInviteLinks, 0, len(result.Admins))
	for _, admin := range result.Admins {
		if parsed := types.ParseChatAdminWithInviteLinks(admin, users); parsed != nil {
			admins = append(admins, parsed)
		}
	}
	return admins, nil
}

// GetChatJoinRequests returns the pending requests to join the chat, fetching
// as many pages as needed to reach the limit (0 returns every request).
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - chatID: the chat the requests were made for
//   - limit: maximum number of requests to return; 0 returns every request
//   - query: text to search for in the requests; empty returns every request
//
// Returns the requests on success.
//
// Returns an error if:
//   - the peer cannot be resolved
//   - an RPC call fails
func (c *InviteLinkMethods) GetChatJoinRequests(ctx context.Context, chatID int64, limit int, query string) ([]*types.ChatJoinRequest, error) {
	c.Log.Debugf("GetChatJoinRequests chat_id=%d limit=%d", chatID, limit)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}
	total := absListingTotal(limit)
	size := int32(pageLimit(total, chatInvitesPageSize))
	offsetDate, offsetUser := int32(0), tg.InputUserClass(&tg.InputUserEmpty{})
	requests := make([]*types.ChatJoinRequest, 0)
	for {
		result, err := c.Raw().MessagesGetChatInviteImporters(ctx, &tg.MessagesGetChatInviteImportersRequest{
			Requested:  true,
			Peer:       peer,
			Q:          query,
			OffsetDate: offsetDate,
			OffsetUser: offsetUser,
			Limit:      size,
		})
		if err != nil {
			return nil, fmt.Errorf("get chat join requests: %w", err)
		}
		if len(result.Importers) == 0 {
			break
		}
		// The importers carry users only, so the chat is described by its ID.
		chat := &types.Chat{ID: chatID}
		users := rawUserMap(result.Users)
		for _, importer := range result.Importers {
			if !importer.Requested {
				continue
			}
			request := &types.ChatJoinRequest{
				Chat:     chat,
				FromUser: types.ParseUser(users[importer.UserID]),
				Date:     time.Unix(int64(importer.Date), 0),
				Bio:      importer.About,
			}
			request.SetBinder(c)
			requests = append(requests, request)
		}
		if len(requests) >= total {
			break
		}
		// The next page starts after the last request of this one.
		last := result.Importers[len(result.Importers)-1]
		offsetDate = last.Date
		offsetUser = importerOffsetUser(result.Users, last.UserID)
	}
	return trimListing(requests, total), nil
}

// GetChatInviteLinkJoinersCount returns how many users joined the chat
// through inviteLink.
func (c *InviteLinkMethods) GetChatInviteLinkJoinersCount(ctx context.Context, chatID int64, inviteLink string) (int32, error) {
	c.Log.Debugf("GetChatInviteLinkJoinersCount chat_id=%d", chatID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return 0, fmt.Errorf("resolve peer: %w", err)
	}
	result, err := c.Raw().MessagesGetChatInviteImporters(ctx, &tg.MessagesGetChatInviteImportersRequest{
		Peer:       peer,
		Link:       inviteLink,
		OffsetUser: &tg.InputUserEmpty{},
		Limit:      1,
	})
	if err != nil {
		return 0, fmt.Errorf("get chat invite importers: %w", err)
	}
	return result.Count, nil
}

// GetChatAdminInviteLinksCount returns how many invite links an administrator
// of the chat created, counting only revoked ones when revoked is true.
func (c *InviteLinkMethods) GetChatAdminInviteLinksCount(ctx context.Context, chatID int64, adminID int64, revoked bool) (int32, error) {
	c.Log.Debugf("GetChatAdminInviteLinksCount chat_id=%d admin_id=%d", chatID, adminID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return 0, fmt.Errorf("resolve peer: %w", err)
	}
	admin, err := resolveUserID(ctx, c.Client, adminID)
	if err != nil {
		return 0, fmt.Errorf("resolve admin: %w", err)
	}
	result, err := c.Raw().MessagesGetExportedChatInvites(ctx, &tg.MessagesGetExportedChatInvitesRequest{
		Peer:    peer,
		AdminID: admin,
		Revoked: revoked,
		Limit:   1,
	})
	if err != nil {
		return 0, fmt.Errorf("get exported chat invites: %w", err)
	}
	return result.Count, nil
}
