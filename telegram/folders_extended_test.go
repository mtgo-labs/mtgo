package telegram

import (
	"testing"

	"github.com/mtgo-labs/mtgo/tg"
)

func TestGetChatsForFolderInviteLink(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResult(tg.MessagesGetDialogFiltersTypeID, &tg.MessagesDialogFilters{
		Filters: []tg.DialogFilterClass{
			&tg.DialogFilter{
				ID:           2,
				Contacts:     true,
				IncludePeers: []tg.InputPeerClass{&tg.InputPeerChannel{ChannelID: 5}},
			},
			&tg.DialogFilter{
				ID:           3,
				PinnedPeers:  []tg.InputPeerClass{&tg.InputPeerChannel{ChannelID: 5, AccessHash: 1}},
				IncludePeers: []tg.InputPeerClass{&tg.InputPeerUser{UserID: 9}, &tg.InputPeerChannel{ChannelID: 6, AccessHash: 2}},
			},
		},
	})

	chats, err := c.GetChatsForFolderInviteLink(t.Context(), 2)
	if err != nil || len(chats) != 0 {
		t.Fatalf("category folder chats = %+v, %v", chats, err)
	}

	chats, err = c.GetChatsForFolderInviteLink(t.Context(), 3)
	if err != nil {
		t.Fatalf("GetChatsForFolderInviteLink: %v", err)
	}
	if len(chats) != 2 || chats[0].ID != -1_000_000_000_005 || chats[1].ID != -1_000_000_000_006 {
		t.Fatalf("chats = %+v", chats)
	}

	if _, err := c.GetChatsForFolderInviteLink(t.Context(), 99); err == nil {
		t.Fatal("unknown folder succeeded")
	}
}
