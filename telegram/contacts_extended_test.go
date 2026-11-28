package telegram

import (
	"errors"
	"testing"

	"github.com/mtgo-labs/mtgo/tg"
)

func TestGetContactsCount(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResult(tg.ContactsGetContactsTypeID, &tg.ContactsContacts{
		Contacts: []*tg.Contact{{UserID: 7}, {UserID: 8}},
	})

	count, err := c.GetContactsCount(t.Context())
	if err != nil || count != 2 {
		t.Fatalf("GetContactsCount = %d, %v", count, err)
	}
	req, ok := inv.lastCall().(*tg.ContactsGetContactsRequest)
	if !ok || req.Hash != 0 {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestImportContacts(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResult(tg.ContactsImportContactsTypeID, &tg.ContactsImportedContacts{
		Imported: []*tg.ImportedContact{{UserID: 7}},
		Users:    []tg.UserClass{&tg.User{ID: 7, FirstName: "Ann"}},
	})

	contact := &tg.InputPhoneContact{ClientID: 1, Phone: "+15550100", FirstName: "Ann"}
	imported, err := c.ImportContacts(t.Context(), []*tg.InputPhoneContact{contact})
	if err != nil {
		t.Fatalf("ImportContacts: %v", err)
	}
	if imported == nil || len(imported.Imported) != 1 || imported.Imported[0].UserID != 7 {
		t.Fatalf("imported = %+v", imported)
	}
	req, ok := inv.lastCall().(*tg.ContactsImportContactsRequest)
	if !ok || len(req.Contacts) != 1 || req.Contacts[0].Phone != "+15550100" {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	if _, err := c.ImportContacts(t.Context(), nil); !errors.Is(err, ErrContactsRequired) {
		t.Fatalf("ImportContacts without contacts = %v", err)
	}
}

func TestGetBlockedMessageSenders(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResult(tg.ContactsGetBlockedTypeID, &tg.ContactsBlockedSlice{
		Count:   2,
		Blocked: []*tg.PeerBlocked{{PeerID: &tg.PeerUser{UserID: 7}}, {PeerID: &tg.PeerUser{UserID: 8}}},
		Users:   []tg.UserClass{&tg.User{ID: 7, FirstName: "Ann"}, &tg.User{ID: 8, FirstName: "Bob"}},
	})

	senders, err := c.GetBlockedMessageSenders(t.Context(), true, 0, 0)
	if err != nil {
		t.Fatalf("GetBlockedMessageSenders: %v", err)
	}
	if len(senders) != 2 || senders[0].ID != 7 || senders[1].ID != 8 {
		t.Fatalf("senders = %+v", senders)
	}
	req, ok := inv.lastCall().(*tg.ContactsGetBlockedRequest)
	if !ok || !req.MyStoriesFrom || req.Limit != 100 {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestResetSessions(t *testing.T) {
	c, inv := newClientWithMock(t)

	if err := c.ResetSessions(t.Context()); err != nil {
		t.Fatalf("ResetSessions: %v", err)
	}
	if _, ok := inv.lastCall().(*tg.InvokeWithLayerRequest); !ok && inv.lastCall().ConstructorID() != tg.AuthResetAuthorizationsTypeID {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}
