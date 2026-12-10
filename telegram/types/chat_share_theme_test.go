package types

import (
	"testing"

	"github.com/mtgo-labs/mtgo/tg"
)

func TestParseChatShareTheme(t *testing.T) {
	emoji := ParseChatShareTheme(&tg.ShareThemeEmojiBackdrop{
		BackdropID: 4,
		Emojis: []tg.ReactionClass{
			&tg.ReactionEmoji{Emoticon: "😀"},
			&tg.ReactionCustomEmoji{DocumentID: 5369236242682685752},
			&tg.ReactionPaid{},
		},
	})
	if emoji == nil || emoji.Type != ChatShareThemeTypeEmoji || emoji.BackgroundBackdropID != 4 || emoji.Gift != nil {
		t.Fatalf("emoji theme = %+v", emoji)
	}
	// Reactions that name no emoji are dropped.
	if len(emoji.Emojis) != 2 || emoji.Emojis[0].Emoji != "😀" || emoji.Emojis[1].CustomEmojiID != "5369236242682685752" {
		t.Fatalf("emojis = %+v", emoji.Emojis)
	}

	gift := ParseChatShareTheme(&tg.ShareThemeGift{Stargift: &tg.StarGift{ID: 9}})
	if gift == nil || gift.Type != ChatShareThemeTypeUniqueGift || gift.Gift == nil || gift.Gift.ID != 9 || len(gift.Emojis) != 0 {
		t.Fatalf("gift theme = %+v", gift)
	}

	// The default theme is neither variant.
	if ParseChatShareTheme(&tg.ShareThemeDefault{}) != nil || ParseChatShareTheme(nil) != nil {
		t.Fatal("the default share theme has no variant")
	}
}

func TestParseChatShareThemeBackdrop(t *testing.T) {
	b := ParseChatShareThemeBackdrop(&tg.ShareThemeBackdropOption{
		BackdropID: 7, Name: "Aurora", CenterColor: 1, EdgeColor: 2, PatternColor: 3, TextColor: 4,
	})
	if b == nil || b.ID != 7 || b.Name != "Aurora" || b.Colors != (UniqueGiftBackdropColors{CenterColor: 1, EdgeColor: 2, SymbolColor: 3, TextColor: 4}) {
		t.Fatalf("backdrop = %+v", b)
	}
	if ParseChatShareThemeBackdrop(nil) != nil {
		t.Fatal("a nil backdrop must parse as nil")
	}
}

func TestParseEmojiType(t *testing.T) {
	if e := ParseEmojiType(&tg.ReactionEmoji{Emoticon: "❤"}); e == nil || e.Emoji != "❤" || e.CustomEmojiID != "" {
		t.Fatalf("regular emoji = %+v", e)
	}
	if e := ParseEmojiType(&tg.ReactionCustomEmoji{DocumentID: 42}); e == nil || e.CustomEmojiID != "42" || e.Emoji != "" {
		t.Fatalf("custom emoji = %+v", e)
	}
	if ParseEmojiType(&tg.ReactionPaid{}) != nil || ParseEmojiType(nil) != nil {
		t.Fatal("a paid reaction names no emoji")
	}
}
