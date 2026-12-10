package types

import (
	"testing"
	"time"

	"github.com/mtgo-labs/mtgo/tg"
)

func TestParseCommunity(t *testing.T) {
	full := &tg.Community{
		ID:         200,
		AccessHash: 7,
		Title:      "Cats",
		Photo:      &tg.ChatPhotoEmpty{},
		Date:       1700000000,
		AdminRights: &tg.ChatAdminRights{
			Other: true, ChangeInfo: true, ManageLinkedPeers: true, AddAdmins: true, BanUsers: true,
		},
		DefaultBannedRights: &tg.ChatBannedRights{ManageLinkedPeers: true},
	}
	c := ParseCommunity(full)
	if c == nil || c.ID != -1000000000200 || !c.HaveAccess || c.Name != "Cats" || !c.Date.Equal(time.Unix(1700000000, 0)) || c.Raw != full {
		t.Fatalf("community = %+v", c)
	}
	if c.Status == nil || c.Status.Type != CommunityMemberStatusTypeAdministrator || !c.Status.CanBeEdited {
		t.Fatalf("status = %+v", c.Status)
	}
	rights := c.Status.Rights
	if rights == nil || !rights.CanManageCommunity || !rights.CanChangeInfo || !rights.CanEditChatList || !rights.CanPromoteMembers || !rights.CanBanMembers {
		t.Fatalf("rights = %+v", rights)
	}
	if c.Permissions == nil || c.Permissions.CanEditChatList {
		t.Fatalf("permissions = %+v", c.Permissions)
	}

	forbidden := &tg.CommunityForbidden{ID: 200, Title: "Cats"}
	c = ParseCommunity(forbidden)
	if c == nil || c.ID != -1000000000200 || c.HaveAccess || c.Name != "Cats" || c.Photo != nil || c.Permissions != nil {
		t.Fatalf("forbidden community = %+v", c)
	}
	// An inaccessible community carries no status; only the status parser
	// reads a forbidden community, as banned.
	if c.Status != nil {
		t.Fatalf("forbidden status = %+v", c.Status)
	}
	if got := ParseCommunityMemberStatus(forbidden); got == nil || got.Type != CommunityMemberStatusTypeBanned {
		t.Fatalf("status of a forbidden community = %+v", got)
	}

	statuses := []struct {
		raw  *tg.Community
		want CommunityMemberStatusType
	}{
		{&tg.Community{Creator: true}, CommunityMemberStatusTypeCreator},
		{&tg.Community{AdminRights: &tg.ChatAdminRights{}}, CommunityMemberStatusTypeAdministrator},
		{&tg.Community{Left: true}, CommunityMemberStatusTypeLeft},
		{&tg.Community{}, CommunityMemberStatusTypeMember},
	}
	for _, tc := range statuses {
		if got := ParseCommunityMemberStatus(tc.raw); got == nil || got.Type != tc.want {
			t.Fatalf("status of %+v = %+v, want %s", tc.raw, got, tc.want)
		}
	}

	if ParseCommunity(&tg.Channel{ID: 1}) != nil || ParseCommunity(nil) != nil {
		t.Fatal("a non-community object must not parse as a community")
	}
	if ParseCommunityMemberStatus(&tg.Chat{ID: 1}) != nil {
		t.Fatal("a non-community object has no member status")
	}
	if ParseCommunityAdministratorRights(nil) != nil || ParseCommunityPermissions(nil) != nil {
		t.Fatal("absent rights must parse as nil")
	}
	if p := ParseCommunityPermissions(&tg.ChatBannedRights{}); p == nil || !p.CanEditChatList {
		t.Fatalf("permissions = %+v", p)
	}
}

func TestCommunityByID(t *testing.T) {
	pm := NewPeerMapFromClasses(nil, []tg.ChatClass{
		&tg.Channel{ID: 10},
		&tg.Community{ID: 200, Title: "Cats"},
		&tg.CommunityForbidden{ID: 300, Title: "Dogs"},
	})
	if c := communityByID(pm, 200); c == nil || c.Name != "Cats" {
		t.Fatalf("community 200 = %+v", c)
	}
	if c := communityByID(pm, 300); c == nil || c.Name != "Dogs" || c.HaveAccess {
		t.Fatalf("community 300 = %+v", c)
	}
	if c := communityByID(pm, 10); c != nil {
		t.Fatalf("a channel is not a community, got %+v", c)
	}
	if communityByID(pm, 0) != nil || communityByID(nil, 200) != nil {
		t.Fatal("a missing community must resolve as nil")
	}
	// The other peers stay where they were.
	if len(pm.Channels) != 1 || len(pm.Communities) != 2 {
		t.Fatalf("peer map = channels %d communities %d", len(pm.Channels), len(pm.Communities))
	}
}
