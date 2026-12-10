package telegram

import (
	"context"
	"fmt"

	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// InviteLinkOption configures optional parameters when creating or editing a
// chat invite link.
type InviteLinkOption struct {
	// ExpireDate is the Unix timestamp when the invite link expires. nil means
	// the link never expires.
	ExpireDate *int32
	// UsageLimit is the maximum number of times the link can be used. nil means
	// unlimited uses.
	UsageLimit *int32
	// Title is a human-readable name for the invite link.
	Title *string
}

// GetChatInviteLink retrieves an existing exported invite link for the
// specified chat.
//
// Parameters:
//   - ctx: context for cancellation and timeout
//   - chatID: identifier of the chat or channel
//   - link: the invite link string to look up
//
// Returns the ChatInviteLink object or an error if the peer cannot be resolved
// or the link does not exist.
//
// Example:
//
//	link, err := client.GetChatInviteLink(ctx, chatID, "https://t.me/+AbCdEfGh")
//	if err != nil {
//	    log.Fatal(err)
//	}
//	fmt.Printf("Invite link: %s\n", link.InviteLink)
func (c *InviteLinkMethods) GetChatInviteLink(ctx context.Context, chatID int64, link string) (*types.ChatInviteLink, error) {
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}

	rpc := c.Raw()
	result, err := rpc.MessagesGetExportedChatInvite(ctx, &tg.MessagesGetExportedChatInviteRequest{
		Peer: peer,
		Link: link,
	})
	if err != nil {
		return nil, fmt.Errorf("get exported chat invite: %w", err)
	}
	return extractInviteLink(result)
}

// CreateChatInviteLink generates a new invite link for the specified chat. Use
// opts to set an expiration date, usage limit, or title.
//
// Parameters:
//   - ctx: context for cancellation and timeout
//   - chatID: identifier of the chat or channel
//   - opts: optional [InviteLinkOption] configuration
//
// Returns the newly created ChatInviteLink or an error if the peer cannot be
// resolved or the creation fails.
//
// Example:
//
//	link, err := client.CreateChatInviteLink(ctx, chatID, &telegram.InviteLinkOption{
//	    Title:      "Team Invite",
//	    UsageLimit: ptr.Int32(10),
//	})
//	if err != nil {
//	    log.Fatal(err)
//	}
//	fmt.Printf("Created: %s\n", link.InviteLink)
func (c *InviteLinkMethods) CreateChatInviteLink(ctx context.Context, chatID int64, opts ...*InviteLinkOption) (*types.ChatInviteLink, error) {
	c.Log.Debugf("CreateChatInviteLink chat_id=%d", chatID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}
	opt := getOptDef(&InviteLinkOption{}, opts...)
	var expireDate int32
	if opt.ExpireDate != nil {
		expireDate = *opt.ExpireDate
	}
	var usageLimit int32
	if opt.UsageLimit != nil {
		usageLimit = *opt.UsageLimit
	}
	var title string
	if opt.Title != nil {
		title = *opt.Title
	}

	rpc := c.Raw()
	result, err := rpc.MessagesExportChatInvite(ctx, &tg.MessagesExportChatInviteRequest{
		Peer:       peer,
		ExpireDate: expireDate,
		UsageLimit: usageLimit,
		Title:      title,
	})
	if err != nil {
		return nil, fmt.Errorf("export chat invite: %w", err)
	}
	return extractInviteLink(result)
}

// EditChatInviteLink modifies an existing invite link's properties (expiration,
// usage limit, title).
//
// Parameters:
//   - ctx: context for cancellation and timeout
//   - chatID: identifier of the chat or channel
//   - link: the invite link string to edit
//   - opts: optional [InviteLinkOption] with updated values
//
// Returns the modified ChatInviteLink or an error if the peer cannot be
// resolved or the edit fails.
//
// Example:
//
//	updated, err := client.EditChatInviteLink(ctx, chatID, "https://t.me/+AbCdEfGh", &telegram.InviteLinkOption{
//	    UsageLimit: ptr.Int32(50),
//	})
//	if err != nil {
//	    log.Fatal(err)
//	}
//	fmt.Printf("Updated: %s\n", updated.InviteLink)
func (c *InviteLinkMethods) EditChatInviteLink(ctx context.Context, chatID int64, link string, opts ...*InviteLinkOption) (*types.ChatInviteLink, error) {
	c.Log.Debugf("EditChatInviteLink chat_id=%d", chatID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}
	opt := getOptDef(&InviteLinkOption{}, opts...)
	var expireDate int32
	if opt.ExpireDate != nil {
		expireDate = *opt.ExpireDate
	}
	var usageLimit int32
	if opt.UsageLimit != nil {
		usageLimit = *opt.UsageLimit
	}
	var title string
	if opt.Title != nil {
		title = *opt.Title
	}

	rpc := c.Raw()
	result, err := rpc.MessagesEditExportedChatInvite(ctx, &tg.MessagesEditExportedChatInviteRequest{
		Peer:       peer,
		Link:       link,
		ExpireDate: expireDate,
		UsageLimit: usageLimit,
		Title:      title,
	})
	if err != nil {
		return nil, fmt.Errorf("edit exported chat invite: %w", err)
	}
	return extractInviteLink(result)
}

// RevokeChatInviteLink revokes an existing invite link, preventing new users
// from joining with it.
//
// Parameters:
//   - ctx: context for cancellation and timeout
//   - chatID: identifier of the chat or channel
//   - link: the invite link string to revoke
//
// Returns the revoked ChatInviteLink or an error if the peer cannot be resolved
// or the revocation fails.
//
// Example:
//
//	revoked, err := client.RevokeChatInviteLink(ctx, chatID, "https://t.me/+AbCdEfGh")
//	if err != nil {
//	    log.Fatal(err)
//	}
//	fmt.Printf("Revoked: %v\n", revoked.Revoked)
func (c *InviteLinkMethods) RevokeChatInviteLink(ctx context.Context, chatID int64, link string) (*types.ChatInviteLink, error) {
	c.Log.Debugf("RevokeChatInviteLink chat_id=%d", chatID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}

	rpc := c.Raw()
	result, err := rpc.MessagesEditExportedChatInvite(ctx, &tg.MessagesEditExportedChatInviteRequest{
		Revoked: true,
		Peer:    peer,
		Link:    link,
	})
	if err != nil {
		return nil, fmt.Errorf("edit exported chat invite: %w", err)
	}
	return extractInviteLink(result)
}

// ExportChatInviteLink creates a new primary invite link for the specified chat
// and returns the link string. This is a convenience wrapper around
// [Client.CreateChatInviteLink].
//
// Parameters:
//   - ctx: context for cancellation and timeout
//   - chatID: identifier of the chat or channel
//
// Returns the invite link string or an error if creation fails.
//
// Example:
//
//	linkStr, err := client.ExportChatInviteLink(ctx, chatID)
//	if err != nil {
//	    log.Fatal(err)
//	}
//	fmt.Printf("Share this link: %s\n", linkStr)
func (c *InviteLinkMethods) ExportChatInviteLink(ctx context.Context, chatID int64) (string, error) {
	link, err := c.CreateChatInviteLink(ctx, chatID)
	if err != nil {
		return "", err
	}
	return link.InviteLink, nil
}

func extractInviteLink(result tg.ExportedChatInviteClass) (*types.ChatInviteLink, error) {
	switch v := result.(type) {
	case *tg.ChatInviteExported:
		users := make(map[int64]tg.UserClass)
		link := types.ParseChatInviteLink(v, users)
		return link, nil
	default:
		return nil, fmt.Errorf("unexpected invite link type %T", result)
	}
}

// GetChatInviteLinkJoiners returns the users who joined the chat through an
// invite link, fetching as many pages as needed to reach the limit (0 returns
// every joiner).
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - chatID: the chat the invite link belongs to
//   - link: the invite link to list the joiners of
//   - limit: maximum number of joiners to return; 0 returns every joiner
//
// Returns the joiners on success.
//
// Returns an error if:
//   - the peer cannot be resolved
//   - an RPC call fails
func (c *InviteLinkMethods) GetChatInviteLinkJoiners(ctx context.Context, chatID int64, link string, limit int) ([]*types.ChatInviteLinkJoiner, error) {
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}
	total := absListingTotal(limit)
	size := int32(pageLimit(total, chatInvitesPageSize))
	offsetDate, offsetUser := int32(0), tg.InputUserClass(&tg.InputUserEmpty{})
	joiners := make([]*types.ChatInviteLinkJoiner, 0)
	for {
		result, err := c.Raw().MessagesGetChatInviteImporters(ctx, &tg.MessagesGetChatInviteImportersRequest{
			Peer:       peer,
			Link:       link,
			Limit:      size,
			OffsetDate: offsetDate,
			OffsetUser: offsetUser,
		})
		if err != nil {
			return nil, fmt.Errorf("get chat invite importers: %w", err)
		}
		if len(result.Importers) == 0 {
			break
		}
		for _, imp := range result.Importers {
			joiners = append(joiners, types.ParseChatInviteImporter(imp))
		}
		if len(joiners) >= total {
			break
		}
		// The next page starts after the last joiner of this one.
		last := result.Importers[len(result.Importers)-1]
		offsetDate = last.Date
		offsetUser = importerOffsetUser(result.Users, last.UserID)
	}
	return trimListing(joiners, total), nil
}

// GetChatAdminInviteLinks returns the invite links an administrator created
// for a chat, fetching as many pages as needed to reach the limit (0 returns
// every link).
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - chatID: the chat the invite links belong to
//   - adminID: the administrator who created the invite links
//   - limit: maximum number of invite links to return; 0 returns every link
//   - opts: optional choice of the revoked links instead of the active ones
//
// Returns the invite links on success.
//
// Returns an error if:
//   - the peer or the administrator cannot be resolved
//   - an RPC call fails
func (c *InviteLinkMethods) GetChatAdminInviteLinks(ctx context.Context, chatID int64, adminID int64, limit int, opts ...*params.GetChatAdminInviteLinks) ([]*types.ChatInviteLink, error) {
	opt := params.GetOptDef(&params.GetChatAdminInviteLinks{}, opts...)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}
	user, err := resolveUserID(ctx, c.Client, adminID)
	if err != nil {
		return nil, fmt.Errorf("resolve admin: %w", err)
	}
	total := absListingTotal(limit)
	size := int32(pageLimit(total, chatInvitesPageSize))
	offsetDate, offsetLink := int32(0), ""
	links := make([]*types.ChatInviteLink, 0)
	for {
		result, err := c.Raw().MessagesGetExportedChatInvites(ctx, &tg.MessagesGetExportedChatInvitesRequest{
			Peer:       peer,
			AdminID:    user,
			Revoked:    opt.Revoked,
			OffsetDate: offsetDate,
			OffsetLink: offsetLink,
			Limit:      size,
		})
		if err != nil {
			return nil, fmt.Errorf("get exported chat invites: %w", err)
		}
		if len(result.Invites) == 0 {
			break
		}
		users := make(map[int64]tg.UserClass, len(result.Users))
		for _, u := range result.Users {
			if v, ok := u.(*tg.User); ok {
				users[v.ID] = u
			}
		}
		for _, inv := range result.Invites {
			if exported, ok := inv.(*tg.ChatInviteExported); ok {
				links = append(links, types.ParseChatInviteLink(exported, users))
			}
		}
		if len(links) >= total {
			break
		}
		// The next page starts after the last link of this one.
		if exported, ok := result.Invites[len(result.Invites)-1].(*tg.ChatInviteExported); ok {
			offsetDate = exported.Date
			offsetLink = exported.Link
		} else {
			break
		}
	}
	return trimListing(links, total), nil
}

// DeleteChatInviteLink permanently deletes an invite link.
//
// Parameters:
//   - ctx: context for cancellation and timeout
//   - chatID: identifier of the chat or channel
//   - link: the invite link string to delete
//
// Returns an error if the peer cannot be resolved or the deletion fails.
func (c *InviteLinkMethods) DeleteChatInviteLink(ctx context.Context, chatID int64, link string) error {
	c.Log.Debugf("DeleteChatInviteLink chat_id=%d", chatID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return fmt.Errorf("resolve peer: %w", err)
	}
	rpc := c.Raw()
	_, err = rpc.MessagesDeleteExportedChatInvite(ctx, &tg.MessagesDeleteExportedChatInviteRequest{
		Peer: peer,
		Link: link,
	})
	return err
}

// ApproveChatJoinRequest approves a pending join request from a user for a chat
// that requires admin approval.
//
// Parameters:
//   - ctx: context for cancellation and timeout
//   - chatID: identifier of the chat
//   - userID: identifier of the user whose request to approve
//
// Returns an error if the peer or user cannot be resolved or the approval fails.
func (c *InviteLinkMethods) ApproveChatJoinRequest(ctx context.Context, chatID int64, userID int64) error {
	c.Log.Debugf("ApproveChatJoinRequest chat_id=%d user_id=%d", chatID, userID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return fmt.Errorf("resolve peer: %w", err)
	}
	user, err := resolveUserID(ctx, c.Client, userID)
	if err != nil {
		return fmt.Errorf("resolve user: %w", err)
	}
	rpc := c.Raw()
	_, err = rpc.MessagesHideChatJoinRequest(ctx, &tg.MessagesHideChatJoinRequestRequest{
		Approved: true,
		Peer:     peer,
		UserID:   user,
	})
	return err
}

// DeclineChatJoinRequest declines (rejects) a pending join request from a user.
//
// Parameters:
//   - ctx: context for cancellation and timeout
//   - chatID: identifier of the chat
//   - userID: identifier of the user whose request to decline
//
// Returns an error if the peer or user cannot be resolved or the rejection fails.
func (c *InviteLinkMethods) DeclineChatJoinRequest(ctx context.Context, chatID int64, userID int64) error {
	c.Log.Debugf("DeclineChatJoinRequest chat_id=%d user_id=%d", chatID, userID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return fmt.Errorf("resolve peer: %w", err)
	}
	user, err := resolveUserID(ctx, c.Client, userID)
	if err != nil {
		return fmt.Errorf("resolve user: %w", err)
	}
	rpc := c.Raw()
	_, err = rpc.MessagesHideChatJoinRequest(ctx, &tg.MessagesHideChatJoinRequestRequest{
		Approved: false,
		Peer:     peer,
		UserID:   user,
	})
	return err
}
