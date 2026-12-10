package telegram

import (
	"context"
	"fmt"

	"github.com/mtgo-labs/mtgo/tg"
)

// SetInlineGameScore sets the game score for a user in a game message sent
// through the inline mode of the logged-in bot. userID is the player's ID and
// score the new score. force sets the score even when it is lower than the
// current one; editMessage updates the message with the new score.
//
// Note: messages.setInlineGameScore has no noforwards flag; content
// protection cannot be requested here.
func (c *BotsMethods) SetInlineGameScore(ctx context.Context, inlineMessageID tg.InputBotInlineMessageIDClass, userID int64, score int, force, editMessage bool) error {
	c.Log.Debugf("SetInlineGameScore user_id=%d score=%d", userID, score)
	user, err := resolveUserID(ctx, c.Client, userID)
	if err != nil {
		return fmt.Errorf("resolve user: %w", err)
	}
	rpc, err := c.inlineEditRPC(ctx, inlineMessageID)
	if err != nil {
		return err
	}
	_, err = rpc.MessagesSetInlineGameScore(ctx, &tg.MessagesSetInlineGameScoreRequest{
		EditMessage: editMessage,
		Force:       force,
		ID:          inlineMessageID,
		UserID:      user,
		Score:       int32(score),
	})
	if err != nil {
		return fmt.Errorf("set inline game score: %w", err)
	}
	return nil
}
