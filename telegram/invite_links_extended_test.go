package telegram

import (
	"testing"

	"github.com/mtgo-labs/mtgo/tg"
)

func TestHideAllChatJoinRequests(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})

	if err := c.ApproveAllChatJoinRequests(t.Context(), testForumChat, ""); err != nil {
		t.Fatalf("ApproveAllChatJoinRequests: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesHideAllChatJoinRequestsRequest)
	if !ok || !req.Approved || req.Link != "" {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	if err := c.DeclineAllChatJoinRequests(t.Context(), testForumChat, "https://t.me/+abc"); err != nil {
		t.Fatalf("DeclineAllChatJoinRequests: %v", err)
	}
	req, ok = inv.lastCall().(*tg.MessagesHideAllChatJoinRequestsRequest)
	if !ok || req.Approved || req.Link != "https://t.me/+abc" {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestDeleteChatAdminInviteLinksAndCounts(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})
	c.CachePeer(7, &tg.InputPeerUser{UserID: 7, AccessHash: 70})
	inv.setResult(tg.MessagesGetExportedChatInvitesTypeID, &tg.MessagesExportedChatInvites{Count: 4})
	inv.setResult(tg.MessagesGetChatInviteImportersTypeID, &tg.MessagesChatInviteImporters{Count: 9})

	if err := c.DeleteChatAdminInviteLinks(t.Context(), testForumChat, 7); err != nil {
		t.Fatalf("DeleteChatAdminInviteLinks: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesDeleteRevokedExportedChatInvitesRequest)
	if !ok {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	if admin, ok := req.AdminID.(*tg.InputUser); !ok || admin.UserID != 7 {
		t.Fatalf("admin = %#v", req.AdminID)
	}

	count, err := c.GetChatAdminInviteLinksCount(t.Context(), testForumChat, 7, true)
	if err != nil || count != 4 {
		t.Fatalf("GetChatAdminInviteLinksCount = %d, %v", count, err)
	}
	links, ok := inv.lastCall().(*tg.MessagesGetExportedChatInvitesRequest)
	if !ok || !links.Revoked || links.Limit != 1 {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	count, err = c.GetChatInviteLinkJoinersCount(t.Context(), testForumChat, "https://t.me/+abc")
	if err != nil || count != 9 {
		t.Fatalf("GetChatInviteLinkJoinersCount = %d, %v", count, err)
	}
	importers, ok := inv.lastCall().(*tg.MessagesGetChatInviteImportersRequest)
	if !ok || importers.Link != "https://t.me/+abc" || importers.Limit != 1 || importers.Requested {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestGetChatAdminsWithInviteLinks(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})
	inv.setResult(tg.MessagesGetAdminsWithInvitesTypeID, &tg.MessagesChatAdminsWithInvites{
		Admins: []*tg.ChatAdminWithInvites{{AdminID: 7, InvitesCount: 3, RevokedInvitesCount: 1}},
		Users:  []tg.UserClass{&tg.User{ID: 7, FirstName: "Ann"}},
	})

	admins, err := c.GetChatAdminsWithInviteLinks(t.Context(), testForumChat)
	if err != nil {
		t.Fatalf("GetChatAdminsWithInviteLinks: %v", err)
	}
	if len(admins) != 1 || admins[0].ChatInviteLinksCount != 3 || admins[0].Admin == nil || admins[0].Admin.ID != 7 {
		t.Fatalf("admins = %+v", admins)
	}
	if _, ok := inv.lastCall().(*tg.MessagesGetAdminsWithInvitesRequest); !ok {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestGetChatJoinRequests(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})
	inv.setResultPages(tg.MessagesGetChatInviteImportersTypeID,
		&tg.MessagesChatInviteImporters{
			Importers: []*tg.ChatInviteImporter{
				{Requested: true, UserID: 7, Date: 1700000000, About: "let me in"},
				{UserID: 8, Date: 1700000001},
			},
			Users: []tg.UserClass{&tg.User{ID: 7, FirstName: "Ann"}},
		},
		&tg.MessagesChatInviteImporters{})
	requests, err := c.GetChatJoinRequests(t.Context(), testForumChat, 0, "")
	if err != nil {
		t.Fatalf("GetChatJoinRequests: %v", err)
	}
	if len(requests) != 1 {
		t.Fatalf("requests = %+v", requests)
	}
	request := requests[0]
	if request.FromUser == nil || request.FromUser.ID != 7 || request.Bio != "let me in" || request.Date.Unix() != 1700000000 {
		t.Fatalf("request = %+v", request)
	}
	if request.Chat == nil || request.Chat.ID != testForumChat {
		t.Fatalf("chat = %+v", request.Chat)
	}
	req, ok := inv.lastCall().(*tg.MessagesGetChatInviteImportersRequest)
	if !ok || !req.Requested || req.Limit != 100 || req.OffsetDate != 1700000001 {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}
