package telegram

import (
	"context"
	"testing"

	"github.com/mtgo-labs/mtgo/tg"
)

func TestEditBotProfileWidgetData(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResult(tg.BotsEditProfileWidgetDataTypeID, &tg.BoolTrue{})

	if err := c.EditBotProfileWidgetData(context.Background(), `{"v":2}`, 300); err != nil {
		t.Fatalf("EditBotProfileWidgetData() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.BotsEditProfileWidgetDataRequest)
	if !ok {
		t.Fatalf("expected BotsEditProfileWidgetDataRequest, got %T", inv.lastCall())
	}
	if req.PublicData != `{"v":2}` || req.CacheTime != 300 {
		t.Errorf("request = %#v, want new public data with a 300s cache time", req)
	}

	if err := c.EditBotProfileWidgetData(context.Background(), `{"v":3}`, 0); err != nil {
		t.Fatalf("EditBotProfileWidgetData(keep cache time) error: %v", err)
	}
	req, ok = inv.lastCall().(*tg.BotsEditProfileWidgetDataRequest)
	if !ok || req.CacheTime != 0 {
		t.Errorf("request = %#v (%T), want the cache time left unchanged", req, inv.lastCall())
	}
}

func TestEditBotProfileWidgetChatData(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	inv.setResult(tg.BotsEditProfileWidgetChatDataTypeID, &tg.BoolTrue{})

	if err := c.EditBotProfileWidgetChatData(context.Background(), 10, "for-user-10"); err != nil {
		t.Fatalf("EditBotProfileWidgetChatData() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.BotsEditProfileWidgetChatDataRequest)
	if !ok {
		t.Fatalf("expected BotsEditProfileWidgetChatDataRequest, got %T", inv.lastCall())
	}
	user, ok := req.UserID.(*tg.InputUser)
	if !ok || user.UserID != 10 || req.ChatData != "for-user-10" {
		t.Errorf("request = %#v, want per-chat data for user 10", req)
	}
}

func TestGetBotProfileWidgetQueryAnswer(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	inv.setResult(tg.BotsGetProfileWidgetQueryAnswerTypeID, &tg.MessagesBotWidgetQueryAnswer{Result: `{"rows":[1]}`})

	answer, err := c.GetBotProfileWidgetQueryAnswer(context.Background(), 10, &tg.WidgetQueryTypeData{}, []byte("ask"))
	if err != nil {
		t.Fatalf("GetBotProfileWidgetQueryAnswer() error: %v", err)
	}
	if answer != `{"rows":[1]}` {
		t.Errorf("answer = %q, want the bot's payload", answer)
	}
	req, ok := inv.lastCall().(*tg.BotsGetProfileWidgetQueryAnswerRequest)
	if !ok {
		t.Fatalf("expected BotsGetProfileWidgetQueryAnswerRequest, got %T", inv.lastCall())
	}
	if req.Bot == nil || string(req.Data) != "ask" {
		t.Errorf("request = %#v, want the query data for bot 10", req)
	}
	if _, ok := req.QueryType.(*tg.WidgetQueryTypeData); !ok {
		t.Errorf("query type = %T, want the data query type", req.QueryType)
	}

	inv.setResult(tg.BotsGetProfileWidgetQueryAnswerTypeID, &tg.MessagesBotWidgetQueryAnswer{})
	answer, err = c.GetBotProfileWidgetQueryAnswer(context.Background(), 10, &tg.WidgetQueryTypeData{}, []byte("ask"))
	if err != nil || answer != "" {
		t.Errorf("empty answer = %q, %v, want an empty string", answer, err)
	}
}

func TestGetBotProfileWidgetPublicData(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	inv.setResult(tg.BotsGetProfileWidgetPublicDataTypeID, &tg.MessagesWidgetPublicData{
		Hash: 7, Data: `{"v":1}`, Period: 60,
	})

	data, err := c.GetBotProfileWidgetPublicData(context.Background(), 10, 0)
	if err != nil {
		t.Fatalf("GetBotProfileWidgetPublicData() error: %v", err)
	}
	if data.NotModified || data.Data != `{"v":1}` || data.Hash != 7 || data.Period != 60 {
		t.Fatalf("data = %#v, want the full payload", data)
	}
	req, ok := inv.lastCall().(*tg.BotsGetProfileWidgetPublicDataRequest)
	if !ok || req.Hash != 0 || req.Bot == nil {
		t.Errorf("request = %#v (%T), want the bot's data from hash 0", req, inv.lastCall())
	}

	inv.setResult(tg.BotsGetProfileWidgetPublicDataTypeID, &tg.MessagesWidgetPublicDataNotModified{Period: 60})
	data, err = c.GetBotProfileWidgetPublicData(context.Background(), 10, 7)
	if err != nil {
		t.Fatalf("GetBotProfileWidgetPublicData(not modified) error: %v", err)
	}
	if !data.NotModified || data.Period != 60 {
		t.Fatalf("data = %#v, want not-modified with the polling period", data)
	}
	req, ok = inv.lastCall().(*tg.BotsGetProfileWidgetPublicDataRequest)
	if !ok || req.Hash != 7 {
		t.Errorf("request = %#v (%T), want the previous hash 7", req, inv.lastCall())
	}
}
