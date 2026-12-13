package telegram

import (
	"context"
	"fmt"

	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// sendEphemeralMessage sends an ephemeral message through the
// ephemeral.sendMessage request: the message is shown to one user in place
// of a widget message their client renders live, instead of landing in the
// chat history. text and entities are the message, already parsed; media is
// the media it carries, if any.
func (c *Client) sendEphemeralMessage(ctx context.Context, peer tg.InputPeerClass, media tg.InputMediaClass, text string, entities []tg.MessageEntityClass, opt *params.SendMessage) (*types.Message, error) {
	receiver, err := resolveUserID(ctx, c, opt.Ephemeral.ReceiverUserID)
	if err != nil {
		return nil, fmt.Errorf("resolve receiver: %w", err)
	}
	req := &tg.EphemeralSendMessageRequest{
		InvertMedia: opt.InvertMedia || opt.ShowCaptionAboveMedia,
		Anchor:      opt.Ephemeral.ReplaceCallbackQueryMessage,
		Noforwards:  opt.NoForwards || opt.ProtectContent,
		Peer:        peer,
		ReceiverID:  receiver,
		QueryID:     opt.Ephemeral.CallbackQueryID,
		Message:     text,
		Entities:    entities,
		Media:       media,
		ReplyMarkup: opt.ReplyMarkup,
		RichMessage: opt.RichMessage,
		RandomID:    c.RandomID(),
		ReplyTo:     buildReplyTo(opt.ReplyTo, opt.ReplyToMessageID, opt.MessageThreadID),
	}
	result, err := c.Raw().EphemeralSendMessage(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("send ephemeral message: %w", err)
	}
	return extractSingleMessage(result, c, peer)
}
