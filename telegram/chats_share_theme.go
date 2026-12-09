package telegram

import (
	"context"

	"github.com/mtgo-labs/mtgo/telegram/types"
)

// GetChatShareThemeBackdropsTyped is
// [ChatMethods.GetChatShareThemeBackdrops] answering with
// [types.ChatShareThemeBackdrop] values, the backdrops a
// [types.ChatShareTheme] names by its BackgroundBackdropID.
//
// Returns an error if the RPC call fails.
func (c *ChatMethods) GetChatShareThemeBackdropsTyped(ctx context.Context) ([]*types.ChatShareThemeBackdrop, error) {
	options, err := c.GetChatShareThemeBackdrops(ctx)
	if err != nil {
		return nil, err
	}
	backdrops := make([]*types.ChatShareThemeBackdrop, 0, len(options))
	for _, option := range options {
		if parsed := types.ParseChatShareThemeBackdrop(option); parsed != nil {
			backdrops = append(backdrops, parsed)
		}
	}
	return backdrops, nil
}
