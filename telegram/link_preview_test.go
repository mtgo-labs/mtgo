package telegram

import (
	"testing"

	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

func TestResolveLinkPreview(t *testing.T) {
	type o = types.LinkPreviewOptions
	tests := []struct {
		name     string
		call     o
		defaults *o
		want     o
	}{
		{"no defaults", o{URL: "a", ShowAboveText: true}, nil, o{URL: "a", ShowAboveText: true}},
		{"call URL beats call disable", o{IsDisabled: true, URL: "a"}, nil, o{URL: "a"}},
		{"call URL beats call disable and default", o{IsDisabled: true, URL: "a"}, &o{IsDisabled: true, ShowAboveText: true}, o{URL: "a", ShowAboveText: true}},
		{"disabled call beats defaults", o{IsDisabled: true}, &o{URL: "d", ShowAboveText: true}, o{IsDisabled: true}},
		{"disabled default", o{}, &o{IsDisabled: true, URL: "d"}, o{IsDisabled: true}},
		{"disabled default keeps call position", o{ShowAboveText: true}, &o{IsDisabled: true}, o{IsDisabled: true, ShowAboveText: true}},
		{"call URL beats disabled default", o{URL: "a"}, &o{IsDisabled: true}, o{URL: "a"}},
		{"defaults fill gaps", o{}, &o{URL: "d", PreferLargeMedia: true, ShowAboveText: true}, o{URL: "d", PreferLargeMedia: true, ShowAboveText: true}},
		{"call size beats default size", o{PreferSmallMedia: true}, &o{URL: "d", PreferLargeMedia: true}, o{URL: "d", PreferSmallMedia: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resolveLinkPreview(tt.call, tt.defaults); got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func newPreviewClient(t *testing.T, defaults *types.LinkPreviewOptions) (*Client, *mockMessagesInvoker) {
	t.Helper()
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerChannel{ChannelID: 10, AccessHash: 20})
	c.updateConfig(func(cfg *Config) { cfg.LinkPreviewOptions = defaults })
	return c, inv
}

func sentRequest[T tg.TLObject](t *testing.T, inv *mockMessagesInvoker) T {
	t.Helper()
	req, ok := inv.lastCall().(T)
	if !ok {
		t.Fatalf("unexpected request %T", inv.lastCall())
	}
	return req
}

func TestSendMessageLinkPreviewDefaults(t *testing.T) {
	t.Run("disabled", func(t *testing.T) {
		c, inv := newPreviewClient(t, &types.LinkPreviewOptions{IsDisabled: true})
		if _, err := c.SendMessage(t.Context(), 10, "hi"); err != nil {
			t.Fatal(err)
		}
		if req := sentRequest[*tg.MessagesSendMessageRequest](t, inv); !req.Flags.Has(1) {
			t.Errorf("no_webpage not set, flags=%032b", req.Flags)
		}
	})
	t.Run("call URL overrides disabled", func(t *testing.T) {
		c, inv := newPreviewClient(t, &types.LinkPreviewOptions{IsDisabled: true})
		if _, err := c.SendMessage(t.Context(), 10, "hi", &params.SendMessage{LinkPreviewURL: "https://a.b"}); err != nil {
			t.Fatal(err)
		}
		sentRequest[*tg.MessagesSendMediaRequest](t, inv)
	})
	t.Run("call URL beats call disable", func(t *testing.T) {
		c, inv := newPreviewClient(t, nil)
		if _, err := c.SendMessage(t.Context(), 10, "hi", &params.SendMessage{DisableWebPagePreview: true, LinkPreviewURL: "https://a.b"}); err != nil {
			t.Fatal(err)
		}
		req := sentRequest[*tg.MessagesSendMediaRequest](t, inv)
		if page, ok := req.Media.(*tg.InputMediaWebPage); !ok || page.URL != "https://a.b" {
			t.Errorf("media = %#v, want the call's preview URL", req.Media)
		}
	})
	t.Run("default URL keeps SendAs and caller options", func(t *testing.T) {
		c, inv := newPreviewClient(t, &types.LinkPreviewOptions{URL: "https://a.b", PreferLargeMedia: true, ShowAboveText: true})
		opt := &params.SendMessage{SendAs: &tg.InputPeerSelf{}}
		if _, err := c.SendMessage(t.Context(), 10, "hi", opt); err != nil {
			t.Fatal(err)
		}
		req := sentRequest[*tg.MessagesSendMediaRequest](t, inv)
		page, ok := req.Media.(*tg.InputMediaWebPage)
		if !ok || page.URL != "https://a.b" || !page.ForceLargeMedia || !page.Optional {
			t.Errorf("media = %#v", req.Media)
		}
		if req.SendAs == nil || !req.InvertMedia {
			t.Errorf("SendAs = %v, InvertMedia = %v", req.SendAs, req.InvertMedia)
		}
		if opt.LinkPreviewURL != "" || opt.InvertMedia {
			t.Errorf("caller options modified: %+v", opt)
		}
	})
	t.Run("rich message ignores default URL", func(t *testing.T) {
		c, inv := newPreviewClient(t, &types.LinkPreviewOptions{URL: "https://a.b"})
		if _, err := c.SendMessage(t.Context(), 10, "", &params.SendMessage{RichMessage: RichMessageHTML("<p>x</p>", false)}); err != nil {
			t.Fatal(err)
		}
		if req := sentRequest[*tg.MessagesSendMessageRequest](t, inv); req.RichMessage == nil {
			t.Error("rich message lost")
		}
	})
}

func TestEditMessageTextLinkPreview(t *testing.T) {
	t.Run("disabled default", func(t *testing.T) {
		c, inv := newPreviewClient(t, &types.LinkPreviewOptions{IsDisabled: true})
		if _, err := c.EditMessageText(t.Context(), 10, 5, "hi"); err != nil {
			t.Fatal(err)
		}
		if req := sentRequest[*tg.MessagesEditMessageRequest](t, inv); !req.Flags.Has(1) {
			t.Errorf("no_webpage not set, flags=%032b", req.Flags)
		}
	})
	t.Run("default URL is not attached", func(t *testing.T) {
		c, inv := newPreviewClient(t, &types.LinkPreviewOptions{URL: "https://a.b"})
		if _, err := c.EditMessageText(t.Context(), 10, 5, "hi"); err != nil {
			t.Fatal(err)
		}
		if req := sentRequest[*tg.MessagesEditMessageRequest](t, inv); req.Media != nil || req.Flags.Has(14) {
			t.Errorf("media = %#v", req.Media)
		}
	})
	t.Run("call URL beats call disable", func(t *testing.T) {
		c, inv := newPreviewClient(t, nil)
		if _, err := c.EditMessageText(t.Context(), 10, 5, "hi", &params.EditMessage{DisableWebPagePreview: true, LinkPreviewURL: "https://a.b"}); err != nil {
			t.Fatal(err)
		}
		req := sentRequest[*tg.MessagesEditMessageRequest](t, inv)
		if page, ok := req.Media.(*tg.InputMediaWebPage); !ok || page.URL != "https://a.b" || req.Flags.Has(1) {
			t.Errorf("media = %#v, flags=%032b; want the call's preview URL and no no_webpage", req.Media, req.Flags)
		}
	})
	t.Run("call URL with default size", func(t *testing.T) {
		c, inv := newPreviewClient(t, &types.LinkPreviewOptions{PreferSmallMedia: true})
		if _, err := c.EditMessageText(t.Context(), 10, 5, "hi", &params.EditMessage{LinkPreviewURL: "https://a.b"}); err != nil {
			t.Fatal(err)
		}
		req := sentRequest[*tg.MessagesEditMessageRequest](t, inv)
		page, ok := req.Media.(*tg.InputMediaWebPage)
		if !ok || page.URL != "https://a.b" || !page.ForceSmallMedia || !req.Flags.Has(14) {
			t.Errorf("media = %#v, flags=%032b", req.Media, req.Flags)
		}
	})
}

func TestEditInlineTextLinkPreview(t *testing.T) {
	edit := func(t *testing.T, defaults *types.LinkPreviewOptions, opts ...*EditInlineOpts) *tg.MessagesEditInlineBotMessageRequest {
		t.Helper()
		c, inv := newPreviewClient(t, defaults)
		inv.setResult(tg.MessagesEditInlineBotMessageTypeID, &tg.BoolTrue{})
		if _, err := c.EditInlineText(t.Context(), &tg.InputBotInlineMessageID{ID: 2}, "hi", opts...); err != nil {
			t.Fatal(err)
		}
		return sentRequest[*tg.MessagesEditInlineBotMessageRequest](t, inv)
	}
	t.Run("disabled default", func(t *testing.T) {
		req := edit(t, &types.LinkPreviewOptions{IsDisabled: true})
		if !req.NoWebpage || !req.Flags.Has(1) {
			t.Errorf("no_webpage not set, flags=%032b", req.Flags)
		}
	})
	t.Run("default URL is not attached", func(t *testing.T) {
		req := edit(t, &types.LinkPreviewOptions{URL: "https://a.b", ShowAboveText: true})
		if req.Media != nil || req.Flags.Has(14) {
			t.Errorf("media = %#v", req.Media)
		}
		if !req.InvertMedia || !req.Flags.Has(16) {
			t.Errorf("invert_media not set, flags=%032b", req.Flags)
		}
	})
	t.Run("call URL overrides disabled", func(t *testing.T) {
		req := edit(t, &types.LinkPreviewOptions{IsDisabled: true}, &EditInlineOpts{LinkPreviewURL: "https://a.b", LinkPreferLargeMedia: true})
		page, ok := req.Media.(*tg.InputMediaWebPage)
		if !ok || page.URL != "https://a.b" || !page.ForceLargeMedia || !req.Flags.Has(14) || req.NoWebpage || req.Flags.Has(1) {
			t.Errorf("media = %#v, flags=%032b", req.Media, req.Flags)
		}
	})
}

func TestCallbackQueryInlineEditForwardsLinkPreview(t *testing.T) {
	c, inv := newPreviewClient(t, nil)
	inv.setResult(tg.MessagesEditInlineBotMessageTypeID, &tg.BoolTrue{})
	cb := &types.CallbackQuery{InlineMessageID: &tg.InputBotInlineMessageID{ID: 2}}
	cb.SetBinder(c)
	if _, _, err := cb.EditMessageText("hi", &params.EditMessage{LinkPreviewURL: "https://a.b", LinkPreferSmallMedia: true}); err != nil {
		t.Fatal(err)
	}
	req := sentRequest[*tg.MessagesEditInlineBotMessageRequest](t, inv)
	page, ok := req.Media.(*tg.InputMediaWebPage)
	if !ok || page.URL != "https://a.b" || !page.ForceSmallMedia {
		t.Errorf("media = %#v", req.Media)
	}
}
