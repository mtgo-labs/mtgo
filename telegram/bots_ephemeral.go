package telegram

import (
	"context"
	"fmt"

	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// DeleteEphemeralMessage deletes an ephemeral message the logged-in bot sent
// to a user. The boolean reports whether a message was deleted.
func (c *BotsMethods) DeleteEphemeralMessage(ctx context.Context, chatID int64, receiverUserID int64, ephemeralMessageID int32) (bool, error) {
	c.Log.Debugf("DeleteEphemeralMessage chat_id=%d receiver=%d id=%d", chatID, receiverUserID, ephemeralMessageID)
	req := &tg.EphemeralDeleteMessageRequest{ID: ephemeralMessageID}
	if err := c.fillEphemeralRequest(ctx, chatID, receiverUserID, &req.Peer, &req.ReceiverID); err != nil {
		return false, err
	}
	result, err := c.Raw().EphemeralDeleteMessage(ctx, req)
	if err != nil {
		return false, fmt.Errorf("delete ephemeral message: %w", err)
	}
	return result, nil
}

// EditEphemeralMessageText edits the text of an ephemeral message the
// logged-in bot sent to a user and returns the edited message.
func (c *BotsMethods) EditEphemeralMessageText(ctx context.Context, chatID int64, receiverUserID int64, ephemeralMessageID int32, text string, opts ...*params.EditMessage) (*types.Message, error) {
	c.Log.Debugf("EditEphemeralMessageText chat_id=%d receiver=%d id=%d", chatID, receiverUserID, ephemeralMessageID)
	opt := params.GetOptDef(&params.EditMessage{}, opts...)
	message, entities, err := c.parseText(text, opt.ParseMode)
	if err != nil {
		return nil, fmt.Errorf("parse text: %w", err)
	}
	if len(opt.Entities) > 0 {
		entities = opt.Entities
	}
	req := &tg.EphemeralEditMessageRequest{
		ID:          ephemeralMessageID,
		Message:     message,
		Entities:    entities,
		ReplyMarkup: opt.ReplyMarkup,
		InvertMedia: opt.InvertMedia,
		RichMessage: opt.RichMessage,
	}
	if err := c.fillEphemeralRequest(ctx, chatID, receiverUserID, &req.Peer, &req.ReceiverID); err != nil {
		return nil, err
	}
	return c.invokeEphemeralEdit(ctx, req)
}

// EditEphemeralMessageCaption edits the caption of an ephemeral media message
// the logged-in bot sent to a user and returns the edited message.
func (c *BotsMethods) EditEphemeralMessageCaption(ctx context.Context, chatID int64, receiverUserID int64, ephemeralMessageID int32, caption string, opts ...*params.EditMessage) (*types.Message, error) {
	return c.EditEphemeralMessageText(ctx, chatID, receiverUserID, ephemeralMessageID, caption, opts...)
}

// EditEphemeralMessageMedia replaces the media of an ephemeral message the
// logged-in bot sent to a user; the caption comes from the options, and the
// edited message is returned.
func (c *BotsMethods) EditEphemeralMessageMedia(ctx context.Context, chatID int64, receiverUserID int64, ephemeralMessageID int32, media tg.InputMediaClass, opts ...*params.EditMessage) (*types.Message, error) {
	c.Log.Debugf("EditEphemeralMessageMedia chat_id=%d receiver=%d id=%d", chatID, receiverUserID, ephemeralMessageID)
	if media == nil {
		return nil, ErrMediaRequired
	}
	opt := params.GetOptDef(&params.EditMessage{}, opts...)
	req := &tg.EphemeralEditMessageRequest{
		ID:          ephemeralMessageID,
		Media:       media,
		ReplyMarkup: opt.ReplyMarkup,
		InvertMedia: opt.InvertMedia,
	}
	if opt.Caption != "" {
		message, entities, err := c.parseText(opt.Caption, opt.ParseMode)
		if err != nil {
			return nil, fmt.Errorf("parse caption: %w", err)
		}
		req.Message = message
		req.Entities = entities
	}
	if err := c.fillEphemeralRequest(ctx, chatID, receiverUserID, &req.Peer, &req.ReceiverID); err != nil {
		return nil, err
	}
	return c.invokeEphemeralEdit(ctx, req)
}

// EditEphemeralMessageReplyMarkup changes only the reply markup of an
// ephemeral message the logged-in bot sent to a user and returns the edited
// message.
func (c *BotsMethods) EditEphemeralMessageReplyMarkup(ctx context.Context, chatID int64, receiverUserID int64, ephemeralMessageID int32, replyMarkup tg.ReplyMarkupClass) (*types.Message, error) {
	c.Log.Debugf("EditEphemeralMessageReplyMarkup chat_id=%d receiver=%d id=%d", chatID, receiverUserID, ephemeralMessageID)
	req := &tg.EphemeralEditMessageRequest{
		ID:          ephemeralMessageID,
		ReplyMarkup: replyMarkup,
	}
	if err := c.fillEphemeralRequest(ctx, chatID, receiverUserID, &req.Peer, &req.ReceiverID); err != nil {
		return nil, err
	}
	return c.invokeEphemeralEdit(ctx, req)
}

// fillEphemeralRequest sets the chat (when chatID is non-zero) and the
// receiving user of an ephemeral message request.
func (c *Client) fillEphemeralRequest(ctx context.Context, chatID, receiverUserID int64, peer *tg.InputPeerClass, receiver *tg.InputUserClass) error {
	if chatID != 0 {
		resolved, err := resolvePeer(ctx, c, chatID)
		if err != nil {
			return fmt.Errorf("resolve peer: %w", err)
		}
		*peer = resolved
	}
	user, err := resolveUserID(ctx, c, receiverUserID)
	if err != nil {
		return fmt.Errorf("resolve receiver: %w", err)
	}
	*receiver = user
	return nil
}

func (c *Client) invokeEphemeralEdit(ctx context.Context, req *tg.EphemeralEditMessageRequest) (*types.Message, error) {
	result, err := c.Raw().EphemeralEditMessage(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("edit ephemeral message: %w", err)
	}
	return extractSingleMessage(result, c, req.Peer)
}
