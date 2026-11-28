package telegram

import (
	"context"
	"testing"

	"github.com/mtgo-labs/mtgo/tg"
	"github.com/mtgo-labs/mtgo/tgerr"
)

// failingInvoker answers selected constructor IDs with a fixed error and
// delegates everything else to the wrapped invoker.
type failingInvoker struct {
	tg.Invoker
	errs map[uint32]error
}

func (f *failingInvoker) RPCInvoke(ctx context.Context, input tg.TLObject, decode func(*tg.Reader) (tg.TLObject, error)) (tg.TLObject, error) {
	if err, ok := f.errs[input.ConstructorID()]; ok {
		return nil, err
	}
	return f.Invoker.RPCInvoke(ctx, input, decode)
}

func TestCheckBotUsername(t *testing.T) {
	c, inv := newClientWithMock(t)

	free, err := c.CheckBotUsername(t.Context(), "my_bot", true)
	if err != nil || !free {
		t.Fatalf("CheckBotUsername = %v, %v", free, err)
	}
	req, ok := inv.lastCall().(*tg.BotsCheckUsernameRequest)
	if !ok || req.Username != "my_bot" || !req.Additional {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	// The server reports an occupied username as an RPC error, not as false.
	c.testInvoker = &failingInvoker{Invoker: inv, errs: map[uint32]error{
		tg.BotsCheckUsernameTypeID: tgerr.New(400, "USERNAME_OCCUPIED"),
	}}
	if free, err = c.CheckBotUsername(t.Context(), "taken", false); err != nil || free {
		t.Fatalf("CheckBotUsername = %v, %v", free, err)
	}

	c.testInvoker = &failingInvoker{Invoker: inv, errs: map[uint32]error{
		tg.BotsCheckUsernameTypeID: tgerr.New(400, "USERNAME_INVALID"),
	}}
	if free, err = c.CheckBotUsername(t.Context(), "bad username", false); err == nil || free {
		t.Fatalf("CheckBotUsername = %v, %v", free, err)
	}
}

func TestCreateBot(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(99, &tg.InputPeerUser{UserID: 99, AccessHash: 30})
	inv.setResult(tg.BotsCreateBotTypeID, &tg.User{ID: 500, FirstName: "NewBot", Bot: true, Username: "new_bot"})

	bot, err := c.CreateBot(t.Context(), 99, "NewBot", "new_bot", true)
	if err != nil {
		t.Fatalf("CreateBot: %v", err)
	}
	if bot == nil || bot.ID != 500 || !bot.IsBot {
		t.Fatalf("bot = %+v", bot)
	}
	req, ok := inv.lastCall().(*tg.BotsCreateBotRequest)
	if !ok || !req.ViaDeeplink || req.Username != "new_bot" || req.Name != "NewBot" {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	if manager, ok := req.ManagerID.(*tg.InputUser); !ok || manager.UserID != 99 {
		t.Fatalf("manager = %#v", req.ManagerID)
	}
}

func TestManagedBotAccessSettings(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(500, &tg.InputPeerUser{UserID: 500, AccessHash: 50})
	c.CachePeer(7, &tg.InputPeerUser{UserID: 7, AccessHash: 70})
	inv.setResult(tg.BotsGetAccessSettingsTypeID, &tg.BotsAccessSettings{
		Restricted: true,
		AddUsers:   []tg.UserClass{&tg.User{ID: 7, FirstName: "Ann"}},
	})

	settings, err := c.GetManagedBotAccessSettings(t.Context(), 500)
	if err != nil {
		t.Fatalf("GetManagedBotAccessSettings: %v", err)
	}
	if settings == nil || !settings.IsAccessRestricted || len(settings.AddedUsers) != 1 || settings.AddedUsers[0].ID != 7 {
		t.Fatalf("settings = %+v", settings)
	}
	req, ok := inv.lastCall().(*tg.BotsGetAccessSettingsRequest)
	if !ok || req.Bot == nil {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	if err := c.SetManagedBotAccessSettings(t.Context(), 500, true, []int64{7}); err != nil {
		t.Fatalf("SetManagedBotAccessSettings: %v", err)
	}
	edit, ok := inv.lastCall().(*tg.BotsEditAccessSettingsRequest)
	if !ok || !edit.Restricted || len(edit.AddUsers) != 1 {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	if err := c.SetManagedBotAccessSettings(t.Context(), 500, false, []int64{7}); err != nil {
		t.Fatalf("SetManagedBotAccessSettings: %v", err)
	}
	edit, ok = inv.lastCall().(*tg.BotsEditAccessSettingsRequest)
	if !ok || edit.Restricted || len(edit.AddUsers) != 0 {
		t.Fatalf("open request = %#v", inv.lastCall())
	}
}

func TestManagedBotToken(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(500, &tg.InputPeerUser{UserID: 500, AccessHash: 50})
	inv.setResult(tg.BotsExportBotTokenTypeID, &tg.BotsExportedBotToken{Token: "123:abc"})

	token, err := c.GetManagedBotToken(t.Context(), 500)
	if err != nil || token != "123:abc" {
		t.Fatalf("GetManagedBotToken = %q, %v", token, err)
	}
	req, ok := inv.lastCall().(*tg.BotsExportBotTokenRequest)
	if !ok || req.Revoke {
		t.Fatalf("request = %#v", inv.lastCall())
	}

	if token, err = c.ReplaceManagedBotToken(t.Context(), 500); err != nil || token != "123:abc" {
		t.Fatalf("ReplaceManagedBotToken = %q, %v", token, err)
	}
	req, ok = inv.lastCall().(*tg.BotsExportBotTokenRequest)
	if !ok || !req.Revoke {
		t.Fatalf("request = %#v", inv.lastCall())
	}
}

func TestChatJoinRequestQuery(t *testing.T) {
	c, inv := newClientWithMock(t)

	for result, want := range map[ChatJoinRequestQueryResult]tg.JoinChatBotResultClass{
		ChatJoinRequestApprove: &tg.JoinChatBotResultApproved{},
		ChatJoinRequestDecline: &tg.JoinChatBotResultDeclined{},
		ChatJoinRequestQueue:   &tg.JoinChatBotResultQueued{},
	} {
		if err := c.AnswerChatJoinRequestQuery(t.Context(), 42, result); err != nil {
			t.Fatalf("AnswerChatJoinRequestQuery(%d): %v", result, err)
		}
		req, ok := inv.lastCall().(*tg.BotsSetJoinChatResultsRequest)
		if !ok || req.QueryID != 42 || req.Result.ConstructorID() != want.ConstructorID() {
			t.Fatalf("request = %#v, want result %T", inv.lastCall(), want)
		}
	}

	if err := c.SendChatJoinRequestWebApp(t.Context(), 42, "https://app/join"); err != nil {
		t.Fatalf("SendChatJoinRequestWebApp: %v", err)
	}
	req, ok := inv.lastCall().(*tg.BotsSetJoinChatResultsRequest)
	if !ok {
		t.Fatalf("request = %#v", inv.lastCall())
	}
	if web, ok := req.Result.(*tg.JoinChatBotResultWebView); !ok || web.URL != "https://app/join" {
		t.Fatalf("result = %#v", req.Result)
	}
}
