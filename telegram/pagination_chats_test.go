package telegram

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/mtgo-labs/mtgo/internal/peerid"
	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

func chatIDs(chats []*types.Chat) []int64 {
	ids := make([]int64, 0, len(chats))
	for _, chat := range chats {
		ids = append(ids, chat.ID)
	}
	return ids
}

func countIDs(up, down int64) []int64 {
	ids := make([]int64, 0, max(up, down)-min(up, down)+1)
	for id := up; ; {
		ids = append(ids, id)
		if id == down {
			return ids
		}
		if up < down {
			id++
		} else {
			id--
		}
	}
}

// topPeersPage is a page of the top chats listing: the users from up to down,
// all in the "correspondents" category.
func topPeersPage(up, down int64) *tg.ContactsTopPeers {
	page := &tg.ContactsTopPeers{Categories: []*tg.TopPeerCategoryPeers{{Category: &tg.TopPeerCategoryCorrespondents{}}}}
	for _, id := range countIDs(up, down) {
		page.Categories[0].Peers = append(page.Categories[0].Peers, &tg.TopPeer{Peer: &tg.PeerUser{UserID: id}})
		page.Users = append(page.Users, &tg.User{ID: id, FirstName: fmt.Sprintf("user %d", id)})
	}
	return page
}

func TestGetTopChats_Limits(t *testing.T) {
	pages := func() []tg.TLObject {
		return []tg.TLObject{topPeersPage(1, 30), topPeersPage(31, 60), &tg.ContactsTopPeers{}}
	}
	tests := []struct {
		name  string
		limit int
		want  []int64
		calls int
	}{
		{"zero limit reads everything", 0, countIDs(1, 60), 3},
		{"limit one", 1, countIDs(1, 1), 1},
		{"limit below the page size", 7, countIDs(1, 7), 1},
		{"limit equal to the page size", 30, countIDs(1, 30), 1},
		{"limit over one page", 31, countIDs(1, 31), 2},
		{"limit over two pages", 45, countIDs(1, 45), 2},
		{"limit beyond the end", 500, countIDs(1, 60), 3},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c, inv := newClientWithQueue(t, pages()...)

			chats, err := c.GetTopChats(context.Background(), TopChatsPeople, test.limit)
			if err != nil {
				t.Fatalf("GetTopChats(limit %d) error: %v", test.limit, err)
			}
			if got := chatIDs(chats); !slices.Equal(got, test.want) {
				t.Fatalf("chat IDs = %v, want %v", got, test.want)
			}
			if inv.callCount() != test.calls {
				t.Fatalf("RPC calls = %d, want %d", inv.callCount(), test.calls)
			}
			for i := range test.calls {
				req, ok := inv.callAt(t, i).(*tg.ContactsGetTopPeersRequest)
				if !ok {
					t.Fatalf("call %d = %T, want a top peers request", i, inv.callAt(t, i))
				}
				// Every page asks for min(30, limit) chats and skips the ones
				// the pages before it returned.
				if want := int32(min(topPeersPageSize, listingTotal(test.limit))); req.Limit != want {
					t.Errorf("call %d: Limit = %d, want %d", i, req.Limit, want)
				}
				if req.Offset != int32(min(i*30, len(test.want))) {
					t.Errorf("call %d: Offset = %d, want %d", i, req.Offset, min(i*30, len(test.want)))
				}
			}
		})
	}
}

func TestGetTopChats_CategoryFlags(t *testing.T) {
	tests := []struct {
		name     string
		category TopChatCategory
		check    func(*tg.ContactsGetTopPeersRequest) bool
	}{
		{"people", TopChatsPeople, func(r *tg.ContactsGetTopPeersRequest) bool { return r.Correspondents }},
		{"bots", TopChatsBots, func(r *tg.ContactsGetTopPeersRequest) bool { return r.BotsPm }},
		{"inline bots", TopChatsInlineBots, func(r *tg.ContactsGetTopPeersRequest) bool { return r.BotsInline }},
		{"groups", TopChatsGroups, func(r *tg.ContactsGetTopPeersRequest) bool { return r.Groups }},
		{"channels", TopChatsChannels, func(r *tg.ContactsGetTopPeersRequest) bool { return r.Channels }},
		{"phone calls", TopChatsPhoneCalls, func(r *tg.ContactsGetTopPeersRequest) bool { return r.PhoneCalls }},
		{"forward recipients", TopChatsForwardRecipients, func(r *tg.ContactsGetTopPeersRequest) bool { return r.ForwardUsers && r.ForwardChats }},
		{"forward chats", TopChatsForwardChats, func(r *tg.ContactsGetTopPeersRequest) bool { return r.ForwardUsers && r.ForwardChats }},
		{"mini apps", TopChatsMiniApps, func(r *tg.ContactsGetTopPeersRequest) bool { return r.BotsApp }},
		{"guest bots", TopChatsGuestBots, func(r *tg.ContactsGetTopPeersRequest) bool { return r.BotsGuestchat }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c, inv := newClientWithQueue(t, &tg.ContactsTopPeers{})
			if _, err := c.GetTopChats(context.Background(), test.category, 5); err != nil {
				t.Fatalf("GetTopChats() error: %v", err)
			}
			req, ok := inv.lastCall().(*tg.ContactsGetTopPeersRequest)
			if !ok || !test.check(req) {
				t.Fatalf("request = %#v, want the flag of the category", inv.lastCall())
			}
		})
	}
}

func TestGetTopChats_TakesEveryCategoryOfThePage(t *testing.T) {
	c, inv := newClientWithQueue(t, &tg.ContactsTopPeers{
		Categories: []*tg.TopPeerCategoryPeers{
			{Category: &tg.TopPeerCategoryForwardUsers{}, Peers: []*tg.TopPeer{{Peer: &tg.PeerUser{UserID: 10}}}},
			{Category: &tg.TopPeerCategoryForwardChats{}, Peers: []*tg.TopPeer{{Peer: &tg.PeerChannel{ChannelID: 20}}}},
		},
		Users: []tg.UserClass{&tg.User{ID: 10, FirstName: "Ann"}},
		Chats: []tg.ChatClass{&tg.Channel{ID: 20, Title: "News"}},
	}, &tg.ContactsTopPeers{})

	chats, err := c.GetTopChats(context.Background(), TopChatsForwardChats, 0)
	if err != nil {
		t.Fatalf("GetTopChats() error: %v", err)
	}
	// The users and the chats a message was forwarded to are listed together,
	// with the chat and channel IDs marked as elsewhere.
	if got := chatIDs(chats); !slices.Equal(got, []int64{10, peerid.MarkChannel(20)}) {
		t.Fatalf("chat IDs = %v, want [10 %d]", got, peerid.MarkChannel(20))
	}
	if inv.callCount() != 2 {
		t.Fatalf("RPC calls = %d, want 2: the page and the empty one after it", inv.callCount())
	}
}

// participantsPage is a page of the chat member listing with one member per ID.
func participantsPage(ids ...int64) *tg.ChannelsChannelParticipants {
	page := &tg.ChannelsChannelParticipants{Count: 1000}
	for _, id := range ids {
		page.Participants = append(page.Participants, &tg.ChannelParticipant{UserID: id, Date: int32(id)})
		page.Users = append(page.Users, &tg.User{ID: id, FirstName: fmt.Sprintf("user %d", id)})
	}
	return page
}

func memberIDs(members []*types.ChatMember) []int64 {
	ids := make([]int64, 0, len(members))
	for _, member := range members {
		if member.User != nil {
			ids = append(ids, member.User.ID)
		}
	}
	return ids
}

func TestGetChatMembers_Limits(t *testing.T) {
	pages := func() []tg.TLObject {
		return []tg.TLObject{participantsPage(1, 2, 3), participantsPage(4, 5), &tg.ChannelsChannelParticipants{}}
	}
	tests := []struct {
		name  string
		limit int
		want  []int64
		calls int
	}{
		{"zero limit reads everything", 0, []int64{1, 2, 3, 4, 5}, 3},
		{"limit one", 1, []int64{1}, 1},
		{"limit equal to the page size", 3, []int64{1, 2, 3}, 1},
		{"limit over one page", 4, []int64{1, 2, 3, 4}, 2},
		{"limit beyond the end", 500, []int64{1, 2, 3, 4, 5}, 3},
		{"negative limit counts like its absolute value", -4, []int64{1, 2, 3, 4}, 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c, inv := newClientWithQueue(t, pages()...)
			c.CachePeer(pagedChatID, &tg.InputPeerChannel{ChannelID: pagedChatID, AccessHash: pagedChatHash})

			members, err := c.GetChatMembers(context.Background(), pagedChatID, test.limit, 0)
			if err != nil {
				t.Fatalf("GetChatMembers(limit %d) error: %v", test.limit, err)
			}
			if got := memberIDs(members); !slices.Equal(got, test.want) {
				t.Fatalf("member IDs = %v, want %v", got, test.want)
			}
			if inv.callCount() != test.calls {
				t.Fatalf("RPC calls = %d, want %d", inv.callCount(), test.calls)
			}
			for i := range test.calls {
				req, ok := inv.callAt(t, i).(*tg.ChannelsGetParticipantsRequest)
				if !ok {
					t.Fatalf("call %d = %T, want a participants request", i, inv.callAt(t, i))
				}
				// Every page asks for min(200, limit) members and skips the
				// ones the pages before it returned.
				if want := int32(min(chatMembersPageSize, absListingTotal(test.limit))); req.Limit != want {
					t.Errorf("call %d: Limit = %d, want %d", i, req.Limit, want)
				}
				if req.Offset != int32(min(i*3, len(test.want))) {
					t.Errorf("call %d: Offset = %d, want %d", i, req.Offset, min(i*3, len(test.want)))
				}
				if _, ok := req.Filter.(*tg.ChannelParticipantsSearch); !ok {
					t.Errorf("call %d: Filter = %#v, want the search filter", i, req.Filter)
				}
			}
		})
	}
}

func TestGetChatMembers_OffsetAndFilters(t *testing.T) {
	tests := []struct {
		name  string
		opts  *params.GetChatMembers
		check func(*tg.ChannelsGetParticipantsRequest) bool
	}{
		{"query", &params.GetChatMembers{Query: "ann"},
			func(r *tg.ChannelsGetParticipantsRequest) bool {
				f, ok := r.Filter.(*tg.ChannelParticipantsSearch)
				return ok && f.Q == "ann"
			}},
		{"banned", &params.GetChatMembers{Filter: params.ChatMembersBanned, Query: "ann"},
			func(r *tg.ChannelsGetParticipantsRequest) bool {
				_, ok := r.Filter.(*tg.ChannelParticipantsKicked)
				return ok
			}},
		{"restricted", &params.GetChatMembers{Filter: params.ChatMembersRestricted},
			func(r *tg.ChannelsGetParticipantsRequest) bool {
				_, ok := r.Filter.(*tg.ChannelParticipantsBanned)
				return ok
			}},
		{"bots", &params.GetChatMembers{Filter: params.ChatMembersBots},
			func(r *tg.ChannelsGetParticipantsRequest) bool {
				_, ok := r.Filter.(*tg.ChannelParticipantsBots)
				return ok
			}},
		{"recent", &params.GetChatMembers{Filter: params.ChatMembersRecent},
			func(r *tg.ChannelsGetParticipantsRequest) bool {
				_, ok := r.Filter.(*tg.ChannelParticipantsRecent)
				return ok
			}},
		{"administrators", &params.GetChatMembers{Filter: params.ChatMembersAdministrators},
			func(r *tg.ChannelsGetParticipantsRequest) bool {
				_, ok := r.Filter.(*tg.ChannelParticipantsAdmins)
				return ok
			}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c, inv := newClientWithQueue(t, &tg.ChannelsChannelParticipants{})
			c.CachePeer(pagedChatID, &tg.InputPeerChannel{ChannelID: pagedChatID, AccessHash: pagedChatHash})

			if _, err := c.GetChatMembers(context.Background(), pagedChatID, 5, 0, test.opts); err != nil {
				t.Fatalf("GetChatMembers() error: %v", err)
			}
			req, ok := inv.lastCall().(*tg.ChannelsGetParticipantsRequest)
			if !ok || !test.check(req) {
				t.Fatalf("request = %#v, want the %s filter", inv.lastCall(), test.name)
			}
		})
	}
}

func TestGetChatMembers_Offset(t *testing.T) {
	c, inv := newClientWithQueue(t, participantsPage(4, 5), &tg.ChannelsChannelParticipants{})
	c.CachePeer(pagedChatID, &tg.InputPeerChannel{ChannelID: pagedChatID, AccessHash: pagedChatHash})

	members, err := c.GetChatMembers(context.Background(), pagedChatID, 0, 3)
	if err != nil {
		t.Fatalf("GetChatMembers() error: %v", err)
	}
	if got := memberIDs(members); !slices.Equal(got, []int64{4, 5}) {
		t.Fatalf("member IDs = %v, want [4 5]", got)
	}
	// The listing starts after the skipped members and goes on from there.
	first, _ := inv.callAt(t, 0).(*tg.ChannelsGetParticipantsRequest)
	next, _ := inv.callAt(t, 1).(*tg.ChannelsGetParticipantsRequest)
	if first == nil || first.Offset != 3 || next == nil || next.Offset != 5 {
		t.Fatalf("offsets = %d then %d, want 3 then 5", first.Offset, next.Offset)
	}
}

func TestGetChatMembers_BasicGroup(t *testing.T) {
	full := func(participants tg.ChatParticipantsClass) *tg.MessagesChatFull {
		return &tg.MessagesChatFull{
			FullChat: &tg.ChatFull{Participants: participants},
			Users: []tg.UserClass{
				&tg.User{ID: 1, FirstName: "Owner"},
				&tg.User{ID: 2, FirstName: "Admin"},
				&tg.User{ID: 3, FirstName: "Member"},
			},
		}
	}
	participants := tg.ChatParticipantsClass(&tg.ChatParticipants{Participants: []tg.ChatParticipantClass{
		&tg.ChatParticipantCreator{UserID: 1},
		&tg.ChatParticipantAdmin{UserID: 2, InviterID: 1, Date: 5},
		&tg.ChatParticipant{UserID: 3, InviterID: 1, Date: 6},
	}})

	c, inv := newClientWithQueue(t, full(participants))
	c.CachePeer(77, &tg.InputPeerChat{ChatID: 77})

	// A basic group is listed in full by its full information, whatever the
	// limit and the offset are.
	members, err := c.GetChatMembers(context.Background(), 77, 1, 10)
	if err != nil {
		t.Fatalf("GetChatMembers() error: %v", err)
	}
	if len(members) != 3 || members[0].Status != types.ChatMemberStatusOwner || members[1].Status != types.ChatMemberStatusAdministrator || members[2].Status != types.ChatMemberStatusMember {
		t.Fatalf("members = %+v, want the owner, an administrator and a member", members)
	}
	if members[2].InvitedBy == nil || members[2].InvitedBy.ID != 1 {
		t.Fatalf("member inviter = %+v, want user 1", members[2].InvitedBy)
	}
	req, ok := inv.lastCall().(*tg.MessagesGetFullChatRequest)
	if !ok || req.ChatID != 77 || inv.callCount() != 1 {
		t.Fatalf("request = %#v calls = %d, want the full information of chat 77 once", inv.lastCall(), inv.callCount())
	}

	c, inv = newClientWithQueue(t, full(&tg.ChatParticipantsForbidden{}))
	c.CachePeer(77, &tg.InputPeerChat{ChatID: 77})
	members, err = c.GetChatMembers(context.Background(), 77, 0, 0)
	if err != nil {
		t.Fatalf("GetChatMembers(hidden participants) error: %v", err)
	}
	if len(members) != 0 {
		t.Fatalf("members = %+v, want none when the participants are hidden", members)
	}
	if inv.callCount() != 1 {
		t.Fatalf("RPC calls = %d, want the full information once", inv.callCount())
	}
}

// adminLogPage is a page of the admin log with one title change per event ID.
func adminLogPage(ids ...int64) *tg.ChannelsAdminLogResults {
	page := &tg.ChannelsAdminLogResults{}
	for _, id := range ids {
		page.Events = append(page.Events, &tg.ChannelAdminLogEvent{
			ID:     id,
			Date:   int32(id),
			UserID: 7,
			Action: &tg.ChannelAdminLogEventActionChangeTitle{PrevValue: "before", NewValue: "after"},
		})
	}
	page.Users = []tg.UserClass{&tg.User{ID: 7, FirstName: "Admin"}}
	page.Chats = []tg.ChatClass{&tg.Channel{ID: pagedChatID, Title: "Chat"}}
	return page
}

func adminLogIDs(events []*types.ChatEvent) []int64 {
	ids := make([]int64, 0, len(events))
	for _, event := range events {
		ids = append(ids, event.ID)
	}
	return ids
}

func TestGetChatEventLog_Limits(t *testing.T) {
	pages := func() []tg.TLObject {
		return []tg.TLObject{adminLogPage(100, 99, 98), adminLogPage(97, 96), &tg.ChannelsAdminLogResults{}}
	}
	tests := []struct {
		name  string
		limit int
		want  []int64
		calls int
	}{
		{"zero limit reads everything", 0, []int64{100, 99, 98, 97, 96}, 3},
		{"limit one", 1, []int64{100}, 1},
		{"limit equal to the page size", 3, []int64{100, 99, 98}, 1},
		{"limit over one page", 4, []int64{100, 99, 98, 97}, 2},
		{"limit beyond the end", 500, []int64{100, 99, 98, 97, 96}, 3},
		{"negative limit counts like its absolute value", -4, []int64{100, 99, 98, 97}, 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c, inv := newClientWithQueue(t, pages()...)
			c.CachePeer(pagedChatID, &tg.InputPeerChannel{ChannelID: pagedChatID, AccessHash: pagedChatHash})

			events, err := c.GetChatEventLog(context.Background(), pagedChatID, "", test.limit)
			if err != nil {
				t.Fatalf("GetChatEventLog(limit %d) error: %v", test.limit, err)
			}
			if got := adminLogIDs(events); !slices.Equal(got, test.want) {
				t.Fatalf("event IDs = %v, want %v", got, test.want)
			}
			if inv.callCount() != test.calls {
				t.Fatalf("RPC calls = %d, want %d", inv.callCount(), test.calls)
			}
			for i := range test.calls {
				req, ok := inv.callAt(t, i).(*tg.ChannelsGetAdminLogRequest)
				if !ok || req.Q != "" {
					t.Fatalf("call %d = %#v, want an admin log request", i, inv.callAt(t, i))
				}
				// Every page asks for min(100, limit) events. Each page starts
				// below the last event of the page before it.
				if want := int32(min(adminLogPageSize, absListingTotal(test.limit))); req.Limit != want {
					t.Errorf("call %d: Limit = %d, want %d", i, req.Limit, want)
				}
				var wantMax int64
				if i > 0 {
					wantMax = test.want[min(i*3, len(test.want))-1]
				}
				if req.MaxID != wantMax || req.MinID != 0 {
					t.Errorf("call %d: MaxID = %d, want %d", i, req.MaxID, wantMax)
				}
				if req.EventsFilter != nil || req.Admins != nil {
					t.Errorf("call %d: filter = %#v admins = %#v, want none", i, req.EventsFilter, req.Admins)
				}
			}
		})
	}
}

func TestGetChatEventLog_Options(t *testing.T) {
	c, inv := newClientWithQueue(t, adminLogPage(500, 499))
	c.CachePeer(pagedChatID, &tg.InputPeerChannel{ChannelID: pagedChatID, AccessHash: pagedChatHash})
	c.CachePeer(8, &tg.InputPeerUser{UserID: 8, AccessHash: 80})
	c.CachePeer(9, &tg.InputPeerUser{UserID: 9, AccessHash: 90})

	events, err := c.GetChatEventLog(context.Background(), pagedChatID, "title", 2, &params.GetChatEventLog{
		OffsetID: 501,
		Filters: &params.ChatEventLogFilters{
			MessageDeletions:       true,
			MemberJoins:            true,
			MemberRestrictions:     true,
			SubscriptionExtensions: true,
		},
		UserIDs: []int64{8, 9},
	})
	if err != nil {
		t.Fatalf("GetChatEventLog() error: %v", err)
	}
	if got := adminLogIDs(events); !slices.Equal(got, []int64{500, 499}) {
		t.Fatalf("event IDs = %v, want [500 499]", got)
	}
	req, ok := inv.lastCall().(*tg.ChannelsGetAdminLogRequest)
	if !ok || req.Q != "title" || req.MaxID != 501 {
		t.Fatalf("request = %#v, want the search below event 501", inv.lastCall())
	}
	// Member joins also cover invites, member restrictions cover the four
	// kinds of ban events.
	filter := req.EventsFilter
	if filter == nil || !filter.Delete || !filter.Join || !filter.Invite || !filter.Ban || !filter.Unban || !filter.Kick || !filter.Unkick || !filter.SubExtend {
		t.Fatalf("filter = %#v, want deletions, joins, restrictions and subscription extensions", filter)
	}
	if filter.Edit || filter.Leave || filter.Promote || filter.Info || filter.Settings {
		t.Errorf("filter = %#v, want only the switched on kinds", filter)
	}
	if len(req.Admins) != 2 {
		t.Fatalf("admins = %#v, want the two administrators", req.Admins)
	}
	for i, want := range []int64{8, 9} {
		if user, ok := req.Admins[i].(*tg.InputUser); !ok || user.UserID != want {
			t.Errorf("admin %d = %#v, want user %d", i, req.Admins[i], want)
		}
	}
}

func TestGetChatEventLog_Filters(t *testing.T) {
	all := params.ChatEventLogFilters{
		MessageEdits:           true,
		MessageDeletions:       true,
		MessagePins:            true,
		MemberJoins:            true,
		MemberLeaves:           true,
		MemberInvites:          true,
		MemberPromotions:       true,
		MemberRestrictions:     true,
		MemberTagChanges:       true,
		InfoChanges:            true,
		SettingChanges:         true,
		InviteLinkChanges:      true,
		VideoChatChanges:       true,
		ForumChanges:           true,
		SubscriptionExtensions: true,
	}
	filter := all.Filter()
	for name, on := range map[string]bool{
		"join": filter.Join, "leave": filter.Leave, "invite": filter.Invite, "ban": filter.Ban,
		"unban": filter.Unban, "kick": filter.Kick, "unkick": filter.Unkick, "promote": filter.Promote,
		"demote": filter.Demote, "info": filter.Info, "settings": filter.Settings, "pinned": filter.Pinned,
		"edit": filter.Edit, "delete": filter.Delete, "group call": filter.GroupCall, "invites": filter.Invites,
		"forums": filter.Forums, "subscription extensions": filter.SubExtend, "rank": filter.EditRank,
	} {
		if !on {
			t.Errorf("every filter switched on: %s is off", name)
		}
	}
	if filter.Send {
		t.Errorf("every filter switched on: Send is on")
	}
	var none *params.ChatEventLogFilters
	if got := none.Filter(); got != nil {
		t.Errorf("a nil filter = %#v, want none", got)
	}
	if got := (&params.ChatEventLogFilters{}).Filter(); got == nil || *got != (tg.ChannelAdminLogEventsFilter{}) {
		t.Errorf("a filter with nothing switched on = %#v, want every kind off", got)
	}
}

// dialogPage is a page of the dialog listing: one private chat per user ID,
// whose top message is dated and numbered by the ID times ten.
func dialogPage(ids ...int64) *tg.MessagesDialogsSlice {
	page := &tg.MessagesDialogsSlice{Count: 1000}
	for _, id := range ids {
		page.Dialogs = append(page.Dialogs, &tg.Dialog{Peer: &tg.PeerUser{UserID: id}, TopMessage: int32(id * 10)})
		page.Messages = append(page.Messages, &tg.Message{ID: int32(id * 10), Date: int32(id), PeerID: &tg.PeerUser{UserID: id}})
		page.Users = append(page.Users, &tg.User{ID: id, AccessHash: id * 2, FirstName: fmt.Sprintf("user %d", id)})
	}
	return page
}

func TestGetDialogs_Limits(t *testing.T) {
	pages := func() []tg.TLObject {
		return []tg.TLObject{dialogPage(10, 9, 8), dialogPage(7, 6), &tg.MessagesDialogs{}}
	}
	tests := []struct {
		name  string
		limit int
		want  []int64
		calls int
	}{
		{"zero limit reads everything", 0, []int64{10, 9, 8, 7, 6}, 3},
		{"limit one", 1, []int64{10}, 1},
		{"limit equal to the page size", 3, []int64{10, 9, 8}, 1},
		{"limit over one page", 4, []int64{10, 9, 8, 7}, 2},
		{"limit beyond the end", 500, []int64{10, 9, 8, 7, 6}, 3},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c, inv := newClientWithQueue(t, pages()...)

			chats, err := c.GetDialogs(context.Background(), test.limit, 0)
			if err != nil {
				t.Fatalf("GetDialogs(limit %d) error: %v", test.limit, err)
			}
			if got := chatIDs(chats); !slices.Equal(got, test.want) {
				t.Fatalf("chat IDs = %v, want %v", got, test.want)
			}
			if inv.callCount() != test.calls {
				t.Fatalf("RPC calls = %d, want %d", inv.callCount(), test.calls)
			}
			for i := range test.calls {
				req, ok := inv.callAt(t, i).(*tg.MessagesGetDialogsRequest)
				if !ok {
					t.Fatalf("call %d = %T, want a dialogs request", i, inv.callAt(t, i))
				}
				if want := int32(min(dialogsPageSize, listingTotal(test.limit))); req.Limit != want {
					t.Errorf("call %d: Limit = %d, want %d", i, req.Limit, want)
				}
				if i == 0 {
					if req.OffsetID != 0 || req.OffsetDate != 0 {
						t.Errorf("first request = %#v, want it to start from the beginning", req)
					}
					continue
				}
				// The next page starts after the last dialog of the page: by
				// its top message and its chat.
				last := test.want[min(i*3, len(test.want))-1]
				peer, ok := req.OffsetPeer.(*tg.InputPeerUser)
				if !ok || peer.UserID != last || req.OffsetID != int32(last*10) || req.OffsetDate != int32(last) {
					t.Errorf("call %d = %#v, want it to continue after the dialog of user %d", i, req, last)
				}
			}
		})
	}
}

func TestGetDialogs_DialogOrder(t *testing.T) {
	c, inv := newClientWithQueue(t, &tg.MessagesDialogsSlice{
		Dialogs: []tg.DialogClass{
			&tg.Dialog{Peer: &tg.PeerChat{ChatID: 20}, TopMessage: 5},
			&tg.Dialog{Peer: &tg.PeerUser{UserID: 10}, TopMessage: 9},
			// Listed twice: the second entry is skipped.
			&tg.Dialog{Peer: &tg.PeerUser{UserID: 10}, TopMessage: 9},
			// The user no longer exists: skipped.
			&tg.Dialog{Peer: &tg.PeerUser{UserID: 11}, TopMessage: 4},
			// A folder is not a dialog: skipped.
			&tg.DialogFolder{},
		},
		Messages: []tg.MessageClass{
			&tg.Message{ID: 5, Date: 50, PeerID: &tg.PeerChat{ChatID: 20}},
			&tg.Message{ID: 9, Date: 90, PeerID: &tg.PeerUser{UserID: 10}},
		},
		Chats: []tg.ChatClass{
			&tg.Chat{ID: 20, Title: "Group"},
			// A chat without a dialog is not listed.
			&tg.Chat{ID: 21, Title: "Other"},
		},
		Users: []tg.UserClass{
			&tg.User{ID: 10, AccessHash: 20, FirstName: "Ann"},
			&tg.UserEmpty{ID: 11},
			// A user without a dialog is not listed.
			&tg.User{ID: 12, FirstName: "Bob"},
		},
	}, &tg.MessagesDialogsSlice{})

	chats, err := c.GetDialogs(context.Background(), 0, 0)
	if err != nil {
		t.Fatalf("GetDialogs() error: %v", err)
	}
	// The dialogs come in the order of the dialog list, private chats included,
	// with the chat ID marked as elsewhere.
	if got := chatIDs(chats); !slices.Equal(got, []int64{peerid.MarkChat(20), 10}) {
		t.Fatalf("chat IDs = %v, want [%d 10]", got, peerid.MarkChat(20))
	}
	if len(chats) != 2 || chats[0].Title != "Group" || chats[1].FirstName != "Ann" {
		t.Errorf("chats = %+v, want the group and the private chat", chats)
	}
	// The last dialog has no top message: the page before it gives the offset.
	next, ok := inv.callAt(t, 1).(*tg.MessagesGetDialogsRequest)
	if !ok || next.OffsetID != 9 || next.OffsetDate != 90 {
		t.Fatalf("second request = %#v, want it to continue after message 9", inv.callAt(t, 1))
	}
	if peer, ok := next.OffsetPeer.(*tg.InputPeerUser); !ok || peer.UserID != 10 || peer.AccessHash != 20 {
		t.Fatalf("second request offset peer = %#v, want user 10", next.OffsetPeer)
	}
}

func TestGetDialogs_NotModified(t *testing.T) {
	c, inv := newClientWithQueue(t, &tg.MessagesDialogsNotModified{})

	chats, err := c.GetDialogs(context.Background(), 0, 0)
	if err != nil {
		t.Fatalf("GetDialogs() error: %v", err)
	}
	if len(chats) != 0 || inv.callCount() != 1 {
		t.Fatalf("chats = %+v calls = %d, want none after one request", chats, inv.callCount())
	}
}

func TestGetDialogs_Folders(t *testing.T) {
	yes, no := true, false
	tests := []struct {
		name string
		opts *params.GetDialogs
		want func(*tg.MessagesGetDialogsRequest) bool
	}{
		{"defaults", nil, func(r *tg.MessagesGetDialogsRequest) bool {
			return !r.Flags.Has(0) && !r.ExcludePinned
		}},
		{"archive", &params.GetDialogs{FromArchive: &yes}, func(r *tg.MessagesGetDialogsRequest) bool {
			return r.Flags.Has(0) && r.FolderID == 1
		}},
		{"main list", &params.GetDialogs{FromArchive: &no}, func(r *tg.MessagesGetDialogsRequest) bool {
			return r.Flags.Has(0) && r.FolderID == 0
		}},
		{"pinned left out", &params.GetDialogs{ExcludePinned: true}, func(r *tg.MessagesGetDialogsRequest) bool {
			return r.ExcludePinned
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c, inv := newClientWithQueue(t, &tg.MessagesDialogs{})
			if _, err := c.GetDialogs(context.Background(), 5, 0, test.opts); err != nil {
				t.Fatalf("GetDialogs() error: %v", err)
			}
			req, ok := inv.lastCall().(*tg.MessagesGetDialogsRequest)
			if !ok || !test.want(req) {
				t.Fatalf("request = %#v, want the %s folder flags", inv.lastCall(), test.name)
			}
		})
	}
}

func TestGetDialogs_StartCursors(t *testing.T) {
	c, inv := newClientWithQueue(t, &tg.MessagesDialogs{})
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})

	if _, err := c.GetDialogs(context.Background(), 5, 500, &params.GetDialogs{OffsetID: 90, OffsetPeer: 10}); err != nil {
		t.Fatalf("GetDialogs() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesGetDialogsRequest)
	if !ok || req.OffsetDate != 500 || req.OffsetID != 90 {
		t.Fatalf("request = %#v, want the listing to start at message 90 dated 500", inv.lastCall())
	}
	if peer, ok := req.OffsetPeer.(*tg.InputPeerUser); !ok || peer.UserID != 10 {
		t.Fatalf("offset peer = %#v, want user 10", req.OffsetPeer)
	}
}

// forumTopicsPage is a page of the forum topic listing with one topic per ID.
// The top message of topic id is dated and numbered id times ten.
func forumTopicsPage(ids ...int32) *tg.MessagesForumTopics {
	page := &tg.MessagesForumTopics{Count: 1000, Chats: []tg.ChatClass{&tg.Channel{ID: pagedChatID, AccessHash: pagedChatHash, Title: "Forum"}}}
	for _, id := range ids {
		page.Topics = append(page.Topics, &tg.ForumTopic{ID: id, Date: id, TopMessage: id * 10, Title: fmt.Sprintf("topic %d", id)})
		page.Messages = append(page.Messages, &tg.Message{ID: id * 10, Date: id * 10, PeerID: &tg.PeerChannel{ChannelID: pagedChatID}})
	}
	return page
}

func topicIDs(topics []*types.ForumTopic) []int32 {
	ids := make([]int32, 0, len(topics))
	for _, topic := range topics {
		ids = append(ids, topic.ID)
	}
	return ids
}

func TestGetForumTopics_Limits(t *testing.T) {
	pages := func() []tg.TLObject {
		return []tg.TLObject{forumTopicsPage(30, 20, 10), forumTopicsPage(5), &tg.MessagesForumTopics{}}
	}
	tests := []struct {
		name  string
		limit int
		want  []int32
		calls int
	}{
		{"zero limit reads everything", 0, []int32{30, 20, 10, 5}, 3},
		{"limit one", 1, []int32{30}, 1},
		{"limit equal to the page size", 3, []int32{30, 20, 10}, 1},
		{"limit over one page", 4, []int32{30, 20, 10, 5}, 2},
		{"limit beyond the end", 500, []int32{30, 20, 10, 5}, 3},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c, inv := newClientWithQueue(t, pages()...)
			c.CachePeer(pagedChatID, &tg.InputPeerChannel{ChannelID: pagedChatID, AccessHash: pagedChatHash})

			topics, err := c.GetForumTopics(context.Background(), pagedChatID, "", test.limit, 0, 0)
			if err != nil {
				t.Fatalf("GetForumTopics(limit %d) error: %v", test.limit, err)
			}
			if got := topicIDs(topics); !slices.Equal(got, test.want) {
				t.Fatalf("topic IDs = %v, want %v", got, test.want)
			}
			// The top message of every topic is the message of the page.
			for _, topic := range topics {
				if topic.TopMessage == nil || topic.TopMessage.ID != topic.ID*10 || topic.TopMessage.Date.Unix() != int64(topic.ID*10) {
					t.Fatalf("topic %d top message = %+v, want message %d", topic.ID, topic.TopMessage, topic.ID*10)
				}
			}
			if inv.callCount() != test.calls {
				t.Fatalf("RPC calls = %d, want %d", inv.callCount(), test.calls)
			}
			for i := range test.calls {
				req, ok := inv.callAt(t, i).(*tg.MessagesGetForumTopicsRequest)
				if !ok || req.Q != "" {
					t.Fatalf("call %d = %#v, want a forum topics request", i, inv.callAt(t, i))
				}
				if want := int32(min(forumTopicsPageSize, listingTotal(test.limit))); req.Limit != want {
					t.Errorf("call %d: Limit = %d, want %d", i, req.Limit, want)
				}
				if i == 0 {
					if req.OffsetID != 0 || req.OffsetDate != 0 || req.OffsetTopic != 0 {
						t.Errorf("first request = %#v, want it to start from the beginning", req)
					}
					continue
				}
				// The next page starts after the last topic of the page: by
				// that topic and its top message.
				last := test.want[min(i*3, len(test.want))-1]
				if req.OffsetTopic != last || req.OffsetID != last*10 || req.OffsetDate != last*10 {
					t.Errorf("call %d = %#v, want it to continue after topic %d", i, req, last)
				}
			}
		})
	}
}

func TestGetForumTopics_StartCursors(t *testing.T) {
	c, inv := newClientWithQueue(t, &tg.MessagesForumTopics{})
	c.CachePeer(pagedChatID, &tg.InputPeerChannel{ChannelID: pagedChatID, AccessHash: pagedChatHash})

	if _, err := c.GetForumTopics(context.Background(), pagedChatID, "news", 5, 700, 9, &params.GetForumTopics{OffsetID: 90}); err != nil {
		t.Fatalf("GetForumTopics() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesGetForumTopicsRequest)
	if !ok || req.Q != "news" || req.OffsetDate != 700 || req.OffsetTopic != 9 || req.OffsetID != 90 {
		t.Fatalf("request = %#v, want the search to start at topic 9", inv.lastCall())
	}
}

func TestGetForumTopics_DeletedAndCreator(t *testing.T) {
	c, inv := newClientWithQueue(t, &tg.MessagesForumTopics{
		Topics: []tg.ForumTopicClass{
			&tg.ForumTopic{ID: 1, TopMessage: 10, FromID: &tg.PeerUser{UserID: 7}, UnreadPollVotesCount: 3},
			&tg.ForumTopicDeleted{ID: 2},
		},
		Users: []tg.UserClass{&tg.User{ID: 7, FirstName: "Ann"}},
	}, &tg.MessagesForumTopics{})
	c.CachePeer(pagedChatID, &tg.InputPeerChannel{ChannelID: pagedChatID, AccessHash: pagedChatHash})

	topics, err := c.GetForumTopics(context.Background(), pagedChatID, "", 0, 0, 0)
	if err != nil {
		t.Fatalf("GetForumTopics() error: %v", err)
	}
	if len(topics) != 2 {
		t.Fatalf("topics = %+v, want the topic and the deleted one", topics)
	}
	if topics[0].Creator == nil || topics[0].Creator.ID != 7 || topics[0].UnreadPollVoteCount != 3 {
		t.Errorf("topic = %+v, want its creator and its unread poll votes", topics[0])
	}
	if !topics[1].IsDeleted || topics[1].ID != 2 {
		t.Errorf("deleted topic = %+v, want topic 2 flagged as deleted", topics[1])
	}
	if inv.callCount() != 2 {
		t.Fatalf("RPC calls = %d, want 2: the page and the empty one after it", inv.callCount())
	}
}

// blockedPage is a page of the blocked peers listing with one user per ID.
func blockedPage(ids ...int64) *tg.ContactsBlockedSlice {
	page := &tg.ContactsBlockedSlice{Count: 1000}
	for _, id := range ids {
		page.Blocked = append(page.Blocked, &tg.PeerBlocked{PeerID: &tg.PeerUser{UserID: id}, Date: int32(id)})
		page.Users = append(page.Users, &tg.User{ID: id, FirstName: fmt.Sprintf("user %d", id)})
	}
	return page
}

func TestGetBlockedMessageSenders_Limits(t *testing.T) {
	pages := func() []tg.TLObject {
		return []tg.TLObject{blockedPage(1, 2, 3), blockedPage(4, 5), &tg.ContactsBlockedSlice{}}
	}
	tests := []struct {
		name  string
		limit int
		want  []int64
		calls int
	}{
		{"zero limit reads everything", 0, []int64{1, 2, 3, 4, 5}, 3},
		{"limit one", 1, []int64{1}, 1},
		{"limit equal to the page size", 3, []int64{1, 2, 3}, 1},
		{"limit over one page", 4, []int64{1, 2, 3, 4}, 2},
		{"limit beyond the end", 500, []int64{1, 2, 3, 4, 5}, 3},
		{"negative limit counts like its absolute value", -4, []int64{1, 2, 3, 4}, 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c, inv := newClientWithQueue(t, pages()...)

			chats, err := c.GetBlockedMessageSenders(context.Background(), false, 0, test.limit)
			if err != nil {
				t.Fatalf("GetBlockedMessageSenders(limit %d) error: %v", test.limit, err)
			}
			if got := chatIDs(chats); !slices.Equal(got, test.want) {
				t.Fatalf("chat IDs = %v, want %v", got, test.want)
			}
			if inv.callCount() != test.calls {
				t.Fatalf("RPC calls = %d, want %d", inv.callCount(), test.calls)
			}
			for i := range test.calls {
				req, ok := inv.callAt(t, i).(*tg.ContactsGetBlockedRequest)
				if !ok {
					t.Fatalf("call %d = %T, want a blocked peers request", i, inv.callAt(t, i))
				}
				// Every page asks for min(100, limit) peers and skips the
				// ones the pages before it returned.
				if want := int32(min(blockedPageSize, absListingTotal(test.limit))); req.Limit != want {
					t.Errorf("call %d: Limit = %d, want %d", i, req.Limit, want)
				}
				if req.Offset != int32(min(i*3, len(test.want))) {
					t.Errorf("call %d: Offset = %d, want %d", i, req.Offset, min(i*3, len(test.want)))
				}
			}
		})
	}
}

func TestGetBlockedMessageSenders_Offset(t *testing.T) {
	c, inv := newClientWithQueue(t, blockedPage(4, 5), &tg.ContactsBlockedSlice{})

	chats, err := c.GetBlockedMessageSenders(context.Background(), false, 3, 0)
	if err != nil {
		t.Fatalf("GetBlockedMessageSenders() error: %v", err)
	}
	if got := chatIDs(chats); !slices.Equal(got, []int64{4, 5}) {
		t.Fatalf("chat IDs = %v, want [4 5]", got)
	}
	first, _ := inv.callAt(t, 0).(*tg.ContactsGetBlockedRequest)
	next, _ := inv.callAt(t, 1).(*tg.ContactsGetBlockedRequest)
	if first == nil || first.Offset != 3 || next == nil || next.Offset != 5 {
		t.Fatalf("offsets = %d then %d, want 3 then 5", first.Offset, next.Offset)
	}
}

func TestSearchContacts_Limit(t *testing.T) {
	for _, test := range []struct {
		limit int
		want  int32
	}{{0, contactsSearchPageSize}, {7, 7}, {500, contactsSearchPageSize}} {
		c, inv := newClientWithQueue(t, &tg.ContactsFound{})
		if _, err := c.SearchContacts(context.Background(), "alice", test.limit); err != nil {
			t.Fatalf("SearchContacts(limit %d) error: %v", test.limit, err)
		}
		// One request of min(100, limit) results.
		req, ok := inv.lastCall().(*tg.ContactsSearchRequest)
		if !ok || req.Q != "alice" || req.Limit != test.want || inv.callCount() != 1 {
			t.Fatalf("limit %d: request = %#v calls = %d, want Limit %d in one request", test.limit, inv.lastCall(), inv.callCount(), test.want)
		}
	}
}
