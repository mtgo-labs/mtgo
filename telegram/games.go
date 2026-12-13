package telegram

import (
	"context"
	"fmt"

	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// SetGameScore sets the game score for the specified user in a game message.
// chatID identifies the chat containing the game message, messageID is the message ID,
// userID is the player's ID, and score is the new score value. If force is true, the
// score is set even if it's lower than the current one. Returns the edited Message
// or an error.
//
// Note: messages.setGameScore has no noforwards flag; content protection cannot
// be requested here.
func (c *BotsMethods) SetGameScore(ctx context.Context, chatID int64, messageID int64, userID int64, score int, force bool) (*types.Message, error) {
	c.Log.Debugf("SetGameScore chat_id=%d user_id=%d score=%d", chatID, userID, score)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}

	user, err := resolveUserID(ctx, c.Client, userID)
	if err != nil {
		return nil, fmt.Errorf("resolve user: %w", err)
	}

	// Flags derive from fields via SetFlags: edit_message is flags.0 and force
	// is flags.1 (messages.setGameScore#8ef8ecc0 defines no others).
	req := &tg.MessagesSetGameScoreRequest{
		EditMessage: true,
		Force:       force,
		Peer:        peer,
		ID:          int32(messageID),
		UserID:      user,
		Score:       int32(score),
	}
	req.SetFlags()

	rpc := c.Raw()
	result, err := rpc.MessagesSetGameScore(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("set game score: %w", err)
	}
	return extractSingleMessage(result, c.Client, peer)
}

// GetGameHighScores returns the high score table for a game message.
// chatID identifies the chat containing the game, messageID is the message ID,
// and userID is the player whose scores to retrieve. Returns a slice of HighScore
// entries or an error if the peer or user cannot be resolved.
func (c *BotsMethods) GetGameHighScores(ctx context.Context, chatID int64, messageID int64, userID int64) ([]*tg.HighScore, error) {
	c.Log.Debugf("GetGameHighScores chat_id=%d", chatID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}

	user, err := resolveUserID(ctx, c.Client, userID)
	if err != nil {
		return nil, fmt.Errorf("resolve user: %w", err)
	}

	rpc := c.Raw()
	result, err := rpc.MessagesGetGameHighScores(ctx, &tg.MessagesGetGameHighScoresRequest{
		Peer:   peer,
		ID:     int32(messageID),
		UserID: user,
	})
	if err != nil {
		return nil, fmt.Errorf("get game high scores: %w", err)
	}
	return result.Scores, nil
}

// SendGame sends a game message to the specified chat. Only bots can send games,
// and the chat must be a private (1-on-1) conversation with a user.
//
// Parameters:
//   - ctx: context for cancellation and timeout
//   - chatID: target private chat identifier
//   - gameShortName: short name of the game registered with @BotFather
//   - opts: optional [params.SendMessage] overrides (reply markup, scheduling, etc.)
//
// Returns the sent message or an error if the peer cannot be resolved or the
// RPC call fails.
//
// Example:
//
//	msg, err := client.SendGame(ctx, chatID, "myawesomegame")
//	if err != nil {
//	    log.Fatal(err)
//	}
//	fmt.Printf("Game sent, message ID: %d\n", msg.ID)
func (c *MessageMethods) SendGame(ctx context.Context, chatID int64, gameShortName string, opts ...*params.SendMessage) (*types.Message, error) {
	c.Log.Debugf("SendGame chat_id=%d", chatID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}
	opt := params.GetOptDef(&params.SendMessage{}, opts...)
	media := &tg.InputMediaGame{
		ID: &tg.InputGameShortName{ShortName: gameShortName},
	}
	return c.sendMediaInternal(ctx, peer, media, "", opt)
}
