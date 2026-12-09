package types

import (
	"strconv"

	"github.com/mtgo-labs/mtgo/tg"
)

// ChatShareThemeType selects the variant of a ChatShareTheme.
type ChatShareThemeType string

const (
	// ChatShareThemeTypeEmoji is a theme of emoji placed on a background.
	ChatShareThemeTypeEmoji ChatShareThemeType = "emoji"
	// ChatShareThemeTypeUniqueGift is a theme based on a unique gift owned
	// by the user or the chat.
	ChatShareThemeTypeUniqueGift ChatShareThemeType = "unique_gift"
)

// String returns the string representation of the ChatShareThemeType.
func (c ChatShareThemeType) String() string { return string(c) }

// ChatShareTheme is the theme of the screen shown when sharing a link to a
// user or a chat. Type says which variant it is and which fields are set.
type ChatShareTheme struct {
	// Type is the variant of the theme.
	Type ChatShareThemeType
	// Emojis are the regular or custom emoji of an emoji theme, at most six.
	Emojis []*EmojiType
	// BackgroundBackdropID identifies the backdrop used as the background of
	// an emoji theme. Zero stands for the default background.
	// [Client.GetChatShareThemeBackdrops] describes the backdrops.
	BackgroundBackdropID int32
	// Gift is the unique gift a unique-gift theme is based on.
	Gift *Gift
}

// ParseChatShareTheme converts a share theme into a ChatShareTheme. Nil when
// raw is nil or is neither theme variant.
func ParseChatShareTheme(raw tg.ShareThemeClass) *ChatShareTheme {
	switch r := raw.(type) {
	case *tg.ShareThemeEmojiBackdrop:
		if r == nil {
			return nil
		}
		theme := &ChatShareTheme{Type: ChatShareThemeTypeEmoji, BackgroundBackdropID: r.BackdropID}
		for _, reaction := range r.Emojis {
			if emoji := ParseEmojiType(reaction); emoji != nil {
				theme.Emojis = append(theme.Emojis, emoji)
			}
		}
		return theme
	case *tg.ShareThemeGift:
		if r == nil {
			return nil
		}
		return &ChatShareTheme{Type: ChatShareThemeTypeUniqueGift, Gift: ParseGift(r.Stargift)}
	}
	return nil
}

// EmojiType is an emoji: a regular one, or a custom one named by its
// identifier. Exactly one of Emoji and CustomEmojiID is set.
type EmojiType struct {
	// Emoji is a regular emoji.
	Emoji string
	// CustomEmojiID identifies a custom emoji. GetCustomEmojiStickers
	// describes it.
	CustomEmojiID string
}

// ParseEmojiType converts a reaction into the emoji it names. Nil when raw is
// nil or names a paid reaction.
func ParseEmojiType(raw tg.ReactionClass) *EmojiType {
	switch r := raw.(type) {
	case *tg.ReactionEmoji:
		if r == nil {
			return nil
		}
		return &EmojiType{Emoji: r.Emoticon}
	case *tg.ReactionCustomEmoji:
		if r == nil {
			return nil
		}
		return &EmojiType{CustomEmojiID: strconv.FormatInt(r.DocumentID, 10)}
	}
	return nil
}

// UniqueGiftBackdropColors are the colors of a backdrop.
type UniqueGiftBackdropColors struct {
	CenterColor int32
	EdgeColor   int32
	SymbolColor int32
	TextColor   int32
}

// ChatShareThemeBackdrop is a backdrop usable as the background of the screen
// shown when sharing a link to a user or a chat.
type ChatShareThemeBackdrop struct {
	// ID is the identifier of the backdrop.
	ID int32
	// Name is the name of the backdrop.
	Name string
	// Colors are the colors of the backdrop.
	Colors UniqueGiftBackdropColors
}

// ParseChatShareThemeBackdrop converts a backdrop option into a
// ChatShareThemeBackdrop. Nil when raw is nil.
func ParseChatShareThemeBackdrop(raw *tg.ShareThemeBackdropOption) *ChatShareThemeBackdrop {
	if raw == nil {
		return nil
	}
	return &ChatShareThemeBackdrop{
		ID:   raw.BackdropID,
		Name: raw.Name,
		Colors: UniqueGiftBackdropColors{
			CenterColor: raw.CenterColor,
			EdgeColor:   raw.EdgeColor,
			SymbolColor: raw.PatternColor,
			TextColor:   raw.TextColor,
		},
	}
}
