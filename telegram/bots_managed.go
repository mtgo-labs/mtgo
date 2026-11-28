package telegram

import (
	"context"
	"fmt"

	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
	"github.com/mtgo-labs/mtgo/tgerr"
)

// CheckBotUsername reports whether a username is free to be assigned to a
// bot. additional checks it as an extra username rather than the main one.
// An occupied username yields false; other failures, such as an invalid one,
// are returned as errors.
func (c *BotsMethods) CheckBotUsername(ctx context.Context, username string, additional bool) (bool, error) {
	c.Log.Debugf("CheckBotUsername username=%s", username)
	_, err := c.Raw().BotsCheckUsername(ctx, &tg.BotsCheckUsernameRequest{
		Username:   username,
		Additional: additional,
	})
	if err != nil {
		if tgerr.Is(err, tgerr.ErrUsernameOccupied) {
			return false, nil
		}
		return false, fmt.Errorf("check bot username: %w", err)
	}
	return true, nil
}

// CreateBot creates a bot managed by the logged-in user's manager bot and
// returns the new bot. viaLink creates it through a deep link instead of
// directly.
func (c *BotsMethods) CreateBot(ctx context.Context, managerBotUserID int64, name, username string, viaLink bool) (*types.User, error) {
	c.Log.Debugf("CreateBot manager=%d username=%s", managerBotUserID, username)
	manager, err := resolveUserID(ctx, c.Client, managerBotUserID)
	if err != nil {
		return nil, fmt.Errorf("resolve manager bot: %w", err)
	}
	result, err := c.Raw().BotsCreateBot(ctx, &tg.BotsCreateBotRequest{
		Name:        name,
		Username:    username,
		ManagerID:   manager,
		ViaDeeplink: viaLink,
	})
	if err != nil {
		return nil, fmt.Errorf("create bot: %w", err)
	}
	bot := types.ParseUser(result)
	if bot == nil {
		return nil, ErrNoUserInResponse
	}
	return bot, nil
}

// GetManagedBotAccessSettings returns who may use a managed bot.
func (c *BotsMethods) GetManagedBotAccessSettings(ctx context.Context, botUserID int64) (*types.BotAccessSettings, error) {
	c.Log.Debugf("GetManagedBotAccessSettings bot=%d", botUserID)
	bot, err := resolveUserID(ctx, c.Client, botUserID)
	if err != nil {
		return nil, fmt.Errorf("resolve bot: %w", err)
	}
	result, err := c.Raw().BotsGetAccessSettings(ctx, &tg.BotsGetAccessSettingsRequest{
		Bot: bot,
	})
	if err != nil {
		return nil, fmt.Errorf("get bot access settings: %w", err)
	}
	return types.ParseBotAccessSettings(result), nil
}

// SetManagedBotAccessSettings restricts or opens a managed bot. When
// isAccessRestricted is true only the bot's owner and addedUserIDs may use
// it; when it is false everyone may and addedUserIDs is ignored.
func (c *BotsMethods) SetManagedBotAccessSettings(ctx context.Context, botUserID int64, isAccessRestricted bool, addedUserIDs []int64) error {
	c.Log.Debugf("SetManagedBotAccessSettings bot=%d restricted=%v", botUserID, isAccessRestricted)
	bot, err := resolveUserID(ctx, c.Client, botUserID)
	if err != nil {
		return fmt.Errorf("resolve bot: %w", err)
	}
	req := &tg.BotsEditAccessSettingsRequest{
		Bot:        bot,
		Restricted: isAccessRestricted,
	}
	if isAccessRestricted {
		req.AddUsers = make([]tg.InputUserClass, 0, len(addedUserIDs))
		for _, userID := range addedUserIDs {
			user, err := resolveUserID(ctx, c.Client, userID)
			if err != nil {
				return fmt.Errorf("resolve user: %w", err)
			}
			req.AddUsers = append(req.AddUsers, user)
		}
	}
	_, err = c.Raw().BotsEditAccessSettings(ctx, req)
	return err
}

// GetManagedBotToken returns the API token of a managed bot.
func (c *BotsMethods) GetManagedBotToken(ctx context.Context, botUserID int64) (string, error) {
	return c.exportManagedBotToken(ctx, botUserID, false)
}

// ReplaceManagedBotToken revokes the API token of a managed bot and returns
// the new one.
func (c *BotsMethods) ReplaceManagedBotToken(ctx context.Context, botUserID int64) (string, error) {
	return c.exportManagedBotToken(ctx, botUserID, true)
}

func (c *BotsMethods) exportManagedBotToken(ctx context.Context, botUserID int64, revoke bool) (string, error) {
	c.Log.Debugf("exportManagedBotToken bot=%d revoke=%v", botUserID, revoke)
	bot, err := resolveUserID(ctx, c.Client, botUserID)
	if err != nil {
		return "", fmt.Errorf("resolve bot: %w", err)
	}
	result, err := c.Raw().BotsExportBotToken(ctx, &tg.BotsExportBotTokenRequest{
		Bot:    bot,
		Revoke: revoke,
	})
	if err != nil {
		return "", fmt.Errorf("export bot token: %w", err)
	}
	return result.Token, nil
}
