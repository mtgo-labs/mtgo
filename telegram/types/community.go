package types

import (
	"time"

	"github.com/mtgo-labs/mtgo/internal/peerid"
	"github.com/mtgo-labs/mtgo/tg"
)

// Community is a group of chats that share one administrator set. A chat or
// a bot belongs to at most one community.
type Community struct {
	// ID is the marked identifier of the community. It cannot be passed to
	// any method while HaveAccess is false.
	ID int64
	// HaveAccess is false when the community is inaccessible; ID and Name
	// are then the only information known.
	HaveAccess bool
	// Name is the title of the community.
	Name string
	// Photo is the photo of the community. It is suitable for downloads
	// only.
	Photo *ChatPhoto
	// Date is when the logged-in user joined the community, or when the
	// community was created when the user is not a member of any of its
	// chats. Zero when unknown.
	Date time.Time
	// Status is the status of the logged-in user in the community. Nil when
	// the community is inaccessible.
	Status *CommunityMemberStatus
	// Permissions are the actions non-administrator members of the
	// community may take.
	Permissions *CommunityPermissions
	// Raw is the community object the fields were read from.
	Raw any
}

// ParseCommunity converts a community object into a Community. Nil when raw
// is nil or is not a community.
func ParseCommunity(raw tg.ChatClass) *Community {
	switch r := raw.(type) {
	case nil:
		return nil
	case *tg.CommunityForbidden:
		return &Community{
			ID:         peerid.MarkChannel(r.ID),
			HaveAccess: false,
			Name:       r.Title,
			Raw:        r,
		}
	case *tg.Community:
		return &Community{
			ID:          peerid.MarkChannel(r.ID),
			HaveAccess:  r.AccessHash != 0,
			Name:        r.Title,
			Photo:       parseChatPhoto(r.Photo),
			Date:        time.Unix(int64(r.Date), 0),
			Status:      ParseCommunityMemberStatus(r),
			Permissions: ParseCommunityPermissions(r.DefaultBannedRights),
			Raw:         r,
		}
	}
	return nil
}

// CommunityMemberStatusType is the status of a member in a community.
type CommunityMemberStatusType string

const (
	// CommunityMemberStatusTypeCreator is the owner of the community, with
	// every administrator privilege.
	CommunityMemberStatusTypeCreator CommunityMemberStatusType = "creator"
	// CommunityMemberStatusTypeAdministrator is a member with additional
	// privileges.
	CommunityMemberStatusTypeAdministrator CommunityMemberStatusType = "administrator"
	// CommunityMemberStatusTypeMember is a member without additional
	// privileges or restrictions.
	CommunityMemberStatusTypeMember CommunityMemberStatusType = "member"
	// CommunityMemberStatusTypeLeft is not a member of the community.
	CommunityMemberStatusTypeLeft CommunityMemberStatusType = "left"
	// CommunityMemberStatusTypeBanned was banned from the community, which
	// bans them from every chat in it.
	CommunityMemberStatusTypeBanned CommunityMemberStatusType = "banned"
)

// String returns the string representation of the CommunityMemberStatusType.
func (c CommunityMemberStatusType) String() string { return string(c) }

// CommunityMemberStatus describes the status of a member in a community.
type CommunityMemberStatus struct {
	// Type is the kind of status.
	Type CommunityMemberStatusType
	// CanBeEdited is true for an administrator whose privileges the
	// logged-in user can edit.
	CanBeEdited bool
	// Rights are the privileges of an administrator.
	Rights *CommunityAdministratorRights
}

// ParseCommunityMemberStatus reads the status of the logged-in user from a
// community object. Nil when raw is nil or is not a community.
func ParseCommunityMemberStatus(raw tg.ChatClass) *CommunityMemberStatus {
	switch r := raw.(type) {
	case nil:
		return nil
	case *tg.CommunityForbidden:
		return &CommunityMemberStatus{Type: CommunityMemberStatusTypeBanned}
	case *tg.Community:
		switch {
		case r.Creator:
			return &CommunityMemberStatus{Type: CommunityMemberStatusTypeCreator}
		case r.AdminRights != nil:
			return &CommunityMemberStatus{
				Type:        CommunityMemberStatusTypeAdministrator,
				CanBeEdited: true,
				Rights:      ParseCommunityAdministratorRights(r.AdminRights),
			}
		case r.Left:
			return &CommunityMemberStatus{Type: CommunityMemberStatusTypeLeft}
		}
		return &CommunityMemberStatus{Type: CommunityMemberStatusTypeMember}
	}
	return nil
}

// CommunityAdministratorRights are the rights of an administrator in a
// community.
type CommunityAdministratorRights struct {
	// CanManageCommunity is true for every administrator; any other
	// privilege implies it.
	CanManageCommunity bool
	// CanChangeInfo allows changing the community name, photo and other
	// settings.
	CanChangeInfo bool
	// CanEditChatList allows changing the chats added to the community.
	CanEditChatList bool
	// CanPromoteMembers allows adding administrators with a subset of the
	// administrator's own privileges, and demoting administrators promoted
	// directly or indirectly by them.
	CanPromoteMembers bool
	// CanBanMembers allows banning and unbanning community members.
	CanBanMembers bool
}

// ParseCommunityAdministratorRights converts chat administrator rights into
// community administrator rights. Nil when rights is nil.
func ParseCommunityAdministratorRights(rights *tg.ChatAdminRights) *CommunityAdministratorRights {
	if rights == nil {
		return nil
	}
	return &CommunityAdministratorRights{
		CanManageCommunity: rights.Other,
		CanChangeInfo:      rights.ChangeInfo,
		CanEditChatList:    rights.ManageLinkedPeers,
		CanPromoteMembers:  rights.AddAdmins,
		CanBanMembers:      rights.BanUsers,
	}
}

// CommunityPermissions are the actions a member is allowed to take in a
// community.
type CommunityPermissions struct {
	// CanEditChatList allows changing the chats added to the community.
	CanEditChatList bool
}

// ParseCommunityPermissions converts the default banned rights of a community
// into member permissions. Nil when rights is nil.
func ParseCommunityPermissions(rights *tg.ChatBannedRights) *CommunityPermissions {
	if rights == nil {
		return nil
	}
	return &CommunityPermissions{CanEditChatList: !rights.ManageLinkedPeers}
}

// CommunityChatAdded is a service message about a chat being added to a
// community.
type CommunityChatAdded struct {
	// Community is the community the chat now belongs to.
	Community *Community
}

// CommunityChatJoined is a service message about a user joining a chat from
// a community.
type CommunityChatJoined struct {
	// Community is the community the chat was joined from.
	Community *Community
}

// CommunityChatRemoved is a service message about a chat being removed from
// a community.
type CommunityChatRemoved struct{}

// communityByID looks up the community with the raw channel ID in the peer
// map. Nil when the map does not carry it or it is not a community.
func communityByID(pm *PeerMap, communityID int64) *Community {
	if pm == nil || communityID == 0 {
		return nil
	}
	return ParseCommunity(pm.Communities[communityID])
}

// FillChatCommunity fills the community a chat belongs to, looked up in pm by
// the chat's CommunityID. It returns c unchanged when there is nothing to
// fill.
func FillChatCommunity(c *Chat, pm *PeerMap) *Chat {
	if c != nil {
		c.Community = communityByID(pm, c.CommunityID)
	}
	return c
}

// FillUserCommunity fills the community a user belongs to, looked up in pm by
// the user's CommunityID. It returns u unchanged when there is nothing to
// fill.
func FillUserCommunity(u *User, pm *PeerMap) *User {
	if u != nil {
		u.Community = communityByID(pm, u.CommunityID)
	}
	return u
}
