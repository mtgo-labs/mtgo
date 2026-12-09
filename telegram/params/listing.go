package params

import (
	tl "github.com/mtgo-labs/mtgo/tg"
)

// GetChatHistory configures optional parameters for retrieving the history of
// a chat. Fields left at zero values are omitted.
type GetChatHistory struct {
	// Offset is the sequential number of the first message to return. Negative
	// values are also accepted and become useful once OffsetID or OffsetDate
	// is set.
	Offset int
	// OffsetDate is the Unix timestamp of the message to start from: only
	// messages older than it are returned. Zero starts from the newest message.
	OffsetDate int32
	// MinID, when positive, restricts the result to messages with an ID greater
	// than or equal to it.
	MinID int32
	// MaxID, when positive, restricts the result to messages with an ID less
	// than or equal to it.
	MaxID int32
	// Reverse returns the oldest messages first.
	Reverse bool
}

// GetDialogs holds the optional parameters of a dialog listing.
type GetDialogs struct {
	// OffsetID is the ID of the top message of the last dialog of a previous
	// page; the listing continues right after it.
	OffsetID int32
	// OffsetPeer is the chat of the last dialog of a previous page.
	OffsetPeer int64
	// ExcludePinned leaves the pinned dialogs out of the listing.
	ExcludePinned bool
	// FromArchive selects the folder to list: the archive when it is true and
	// the main chat list when it is false. Nil leaves the choice to the server.
	FromArchive *bool
}

// GetForumTopics holds the optional parameters of a forum topic listing.
type GetForumTopics struct {
	// OffsetID is the ID of the top message of the last topic of a previous
	// page; the listing continues right after it.
	OffsetID int32
}

// GetChatAdminInviteLinks holds the optional parameters of an invite link
// listing.
type GetChatAdminInviteLinks struct {
	// Revoked returns the links the administrator revoked instead of the
	// active ones.
	Revoked bool
}

// ChatMembersFilter selects the members that a chat member listing returns.
// The filters apply to channels and supergroups only.
type ChatMembersFilter int

const (
	// ChatMembersSearch matches the members by display name and username. It
	// is the default.
	ChatMembersSearch ChatMembersFilter = iota
	// ChatMembersBanned returns the banned members, optionally matching the
	// query.
	ChatMembersBanned
	// ChatMembersRestricted returns the restricted members, optionally
	// matching the query.
	ChatMembersRestricted
	// ChatMembersBots returns the member bots.
	ChatMembersBots
	// ChatMembersRecent returns the recently active members.
	ChatMembersRecent
	// ChatMembersAdministrators returns the administrators.
	ChatMembersAdministrators
)

// Filter is the protocol filter of the listing, carrying the query of the
// filters that accept one.
func (f ChatMembersFilter) Filter(query string) tl.ChannelParticipantsFilterClass {
	switch f {
	case ChatMembersBanned:
		return &tl.ChannelParticipantsKicked{Q: query}
	case ChatMembersRestricted:
		return &tl.ChannelParticipantsBanned{Q: query}
	case ChatMembersBots:
		return &tl.ChannelParticipantsBots{}
	case ChatMembersRecent:
		return &tl.ChannelParticipantsRecent{}
	case ChatMembersAdministrators:
		return &tl.ChannelParticipantsAdmins{}
	default:
		return &tl.ChannelParticipantsSearch{Q: query}
	}
}

// GetChatMembers holds the optional parameters of a chat member listing.
type GetChatMembers struct {
	// Filter selects the kind of members to return. It defaults to
	// ChatMembersSearch.
	Filter ChatMembersFilter
	// Query filters the members by display name and username. It applies to
	// the search, banned and restricted filters only.
	Query string
}

// ChatEventLogFilters selects the kinds of events an admin log returns. A
// filter that is left off does not restrict the listing on its own; switch on
// the kinds of events to return.
type ChatEventLogFilters struct {
	MessageEdits           bool
	MessageDeletions       bool
	MessagePins            bool
	MemberJoins            bool
	MemberLeaves           bool
	MemberInvites          bool
	MemberPromotions       bool
	MemberRestrictions     bool
	MemberTagChanges       bool
	InfoChanges            bool
	SettingChanges         bool
	InviteLinkChanges      bool
	VideoChatChanges       bool
	ForumChanges           bool
	SubscriptionExtensions bool
}

// Filter is the protocol filter of the listing.
func (f *ChatEventLogFilters) Filter() *tl.ChannelAdminLogEventsFilter {
	if f == nil {
		return nil
	}
	filter := &tl.ChannelAdminLogEventsFilter{
		Ban:       f.MemberRestrictions,
		Unban:     f.MemberRestrictions,
		Kick:      f.MemberRestrictions,
		Unkick:    f.MemberRestrictions,
		Promote:   f.MemberPromotions,
		Demote:    f.MemberPromotions,
		Join:      f.MemberJoins,
		Invite:    f.MemberJoins,
		Info:      f.InfoChanges,
		Settings:  f.SettingChanges,
		Invites:   f.InviteLinkChanges,
		Delete:    f.MessageDeletions,
		Edit:      f.MessageEdits,
		Pinned:    f.MessagePins,
		Leave:     f.MemberLeaves,
		GroupCall: f.VideoChatChanges,
		Forums:    f.ForumChanges,
		SubExtend: f.SubscriptionExtensions,
		EditRank:  f.MemberTagChanges,
	}
	return filter
}

// GetChatEventLog holds the optional parameters of an admin log listing.
type GetChatEventLog struct {
	// OffsetID returns only the events with an ID lower than this one, so a
	// previous listing can be continued from where it stopped.
	OffsetID int64
	// Filters keeps only the switched on kinds of events. Nil returns every
	// kind.
	Filters *ChatEventLogFilters
	// UserIDs keeps only the events caused by these administrators. Empty
	// returns the events of every administrator.
	UserIDs []int64
}
