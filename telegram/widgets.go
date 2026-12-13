package telegram

import (
	"context"
	"fmt"

	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// SendWidget sends an interactive HTML widget message. The widget renders at
// the given pixel dimensions; opts control query support, shared-widget
// mode, per-chat and public data, and the usual send options.
func (c *MessageMethods) SendWidget(ctx context.Context, chatID int64, width, height int32, html string, opts ...*params.SendWidget) (*types.Message, error) {
	c.Log.Debugf("SendWidget chat_id=%d %dx%d", chatID, width, height)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}

	opt := params.GetOptDef(&params.SendWidget{}, opts...)
	media := &tg.InputMediaWidget{
		AllowQueries: opt.AllowQueries,
		SharedWidget: opt.SharedWidget,
		Width:        width,
		Height:       height,
		HTML:         html,
		PublicData:   opt.PublicData,
		ChatData:     opt.ChatData,
	}

	return c.sendMediaInternal(ctx, peer, media, opt.Caption, opt.ToSendMsg())
}

// EditMessageWidgetData updates the public or per-chat data of a widget
// message in place and returns the updated message.
//
// The edit response carries only updateMessageWidgetData (the new data and
// pts, no message object), so the updated message is fetched right after the
// edit; when that fetch fails the edit still landed, and a minimal message
// carrying the ID is returned.
func (c *MessageMethods) EditMessageWidgetData(ctx context.Context, chatID int64, messageID int32, publicData, chatData string) (*types.Message, error) {
	c.Log.Debugf("EditMessageWidgetData chat_id=%d msg=%d", chatID, messageID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}
	result, err := c.Raw().MessagesEditMessageWidgetData(ctx, &tg.MessagesEditMessageWidgetDataRequest{
		Peer:       peer,
		ID:         messageID,
		PublicData: publicData,
		ChatData:   chatData,
	})
	if err != nil {
		return nil, fmt.Errorf("edit message widget data: %w", err)
	}
	if msg, err := extractSingleMessage(result, c.Client, peer); err == nil && msg != nil {
		return msg, nil
	}
	if msgs, err := c.GetMessages(ctx, chatID, []int32{messageID}); err == nil && len(msgs) > 0 && msgs[0] != nil {
		return msgs[0], nil
	}
	return &types.Message{ID: messageID}, nil
}

// EditWidgetData updates the public data of a shared widget by its widget ID.
// cacheTime bounds how long clients may cache the data.
func (c *MessageMethods) EditWidgetData(ctx context.Context, widgetID int64, publicData string, cacheTime int32) error {
	c.Log.Debugf("EditWidgetData widget=%d", widgetID)
	_, err := c.Raw().MessagesEditWidgetData(ctx, &tg.MessagesEditWidgetDataRequest{
		WidgetID:   widgetID,
		PublicData: publicData,
		CacheTime:  cacheTime,
	})
	if err != nil {
		return fmt.Errorf("edit widget data: %w", err)
	}
	return nil
}

// WidgetPublicData is the public state of a widget message. When NotModified
// is true the data is unchanged and Period is the server's refresh hint.
type WidgetPublicData struct {
	// Data is the widget's public data payload.
	Data string
	// Hash identifies the data revision.
	Hash int64
	// Period is the recommended polling interval in seconds.
	Period int32
	// NotModified reports that the data is unchanged since the given hash.
	NotModified bool
}

// GetWidgetPublicData fetches the public data of a widget message. Pass the
// previous hash to receive the NotModified short form.
// Bots cannot call this method (the server answers BOT_METHOD_INVALID);
// it serves client sessions polling a widget's shared data.
func (c *MessageMethods) GetWidgetPublicData(ctx context.Context, chatID int64, messageID int32, hash int64) (*WidgetPublicData, error) {
	c.Log.Debugf("GetWidgetPublicData chat_id=%d msg=%d", chatID, messageID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}
	result, err := c.Raw().MessagesGetWidgetPublicData(ctx, &tg.MessagesGetWidgetPublicDataRequest{
		Peer:  peer,
		MsgID: messageID,
		Hash:  hash,
	})
	if err != nil {
		return nil, fmt.Errorf("get widget public data: %w", err)
	}
	switch v := result.(type) {
	case *tg.MessagesWidgetPublicData:
		return &WidgetPublicData{Data: v.Data, Hash: v.Hash, Period: v.Period}, nil
	case *tg.MessagesWidgetPublicDataNotModified:
		return &WidgetPublicData{NotModified: true, Period: v.Period}, nil
	default:
		return nil, fmt.Errorf("get widget public data: unexpected result %T", result)
	}
}

// AnswerWidgetQuery answers a widget query issued by a widget message of the
// logged-in bot. result carries the widget-visible reply payload.
func (c *BotsMethods) AnswerWidgetQuery(ctx context.Context, queryID int64, result string) error {
	c.Log.Debugf("AnswerWidgetQuery query=%d", queryID)
	_, err := c.Raw().MessagesSetBotWidgetQueryAnswer(ctx, &tg.MessagesSetBotWidgetQueryAnswerRequest{
		QueryID: queryID,
		Result:  result,
	})
	if err != nil {
		return fmt.Errorf("answer widget query: %w", err)
	}
	return nil
}

// EditBotProfileWidgetData updates the public data of the logged-in bot's
// profile widget. cacheTime bounds in seconds how long clients may cache the
// data (5 to 3600); pass 0 to keep the current duration.
func (c *BotsMethods) EditBotProfileWidgetData(ctx context.Context, publicData string, cacheTime int32) error {
	c.Log.Debugf("EditBotProfileWidgetData cache_time=%d", cacheTime)
	_, err := c.Raw().BotsEditProfileWidgetData(ctx, &tg.BotsEditProfileWidgetDataRequest{
		CacheTime:  cacheTime,
		PublicData: publicData,
	})
	if err != nil {
		return fmt.Errorf("edit bot profile widget data: %w", err)
	}
	return nil
}

// EditBotProfileWidgetChatData updates the logged-in bot's profile widget
// data for one user.
func (c *BotsMethods) EditBotProfileWidgetChatData(ctx context.Context, userID int64, chatData string) error {
	c.Log.Debugf("EditBotProfileWidgetChatData user_id=%d", userID)
	user, err := resolveUserID(ctx, c.Client, userID)
	if err != nil {
		return fmt.Errorf("resolve user: %w", err)
	}
	_, err = c.Raw().BotsEditProfileWidgetChatData(ctx, &tg.BotsEditProfileWidgetChatDataRequest{
		UserID:   user,
		ChatData: chatData,
	})
	if err != nil {
		return fmt.Errorf("edit bot profile widget chat data: %w", err)
	}
	return nil
}

// GetBotProfileWidgetQueryAnswer sends a profile widget query to a bot and
// returns its answer; an empty string when the bot returned no data. The
// server answers with an RPC error when the bot fails to answer before the
// query times out.
func (c *BotsMethods) GetBotProfileWidgetQueryAnswer(ctx context.Context, botUserID int64, queryType tg.WidgetQueryTypeClass, data []byte) (string, error) {
	c.Log.Debugf("GetBotProfileWidgetQueryAnswer bot=%d", botUserID)
	bot, err := resolveUserID(ctx, c.Client, botUserID)
	if err != nil {
		return "", fmt.Errorf("resolve user: %w", err)
	}
	result, err := c.Raw().BotsGetProfileWidgetQueryAnswer(ctx, &tg.BotsGetProfileWidgetQueryAnswerRequest{
		Bot:       bot,
		QueryType: queryType,
		Data:      data,
	})
	if err != nil {
		return "", fmt.Errorf("get bot profile widget query answer: %w", err)
	}
	return result.Result, nil
}

// GetBotProfileWidgetPublicData fetches the public data of a bot's profile
// widget; call it while the widget is visible and has requested polling.
// Pass the previous hash to receive the NotModified short form.
func (c *BotsMethods) GetBotProfileWidgetPublicData(ctx context.Context, botUserID int64, hash int64) (*WidgetPublicData, error) {
	c.Log.Debugf("GetBotProfileWidgetPublicData bot=%d hash=%d", botUserID, hash)
	bot, err := resolveUserID(ctx, c.Client, botUserID)
	if err != nil {
		return nil, fmt.Errorf("resolve user: %w", err)
	}
	result, err := c.Raw().BotsGetProfileWidgetPublicData(ctx, &tg.BotsGetProfileWidgetPublicDataRequest{
		Bot:  bot,
		Hash: hash,
	})
	if err != nil {
		return nil, fmt.Errorf("get bot profile widget public data: %w", err)
	}
	switch v := result.(type) {
	case *tg.MessagesWidgetPublicData:
		return &WidgetPublicData{Data: v.Data, Hash: v.Hash, Period: v.Period}, nil
	case *tg.MessagesWidgetPublicDataNotModified:
		return &WidgetPublicData{NotModified: true, Period: v.Period}, nil
	default:
		return nil, fmt.Errorf("get bot profile widget public data: unexpected result %T", result)
	}
}

// SendSharedWidget sends a shared widget the logged-in bot created earlier,
// identified by widgetID, to a chat. chatData is the widget data specific to
// this message (up to 1024 bytes); caption and opts are the usual send
// options.
//
// Widgets can currently only be sent to private chats, and a sent widget is
// protected from forwarding.
func (c *MessageMethods) SendSharedWidget(ctx context.Context, chatID int64, widgetID int64, chatData, caption string, opts ...*params.SendMessage) (*types.Message, error) {
	c.Log.Debugf("SendSharedWidget chat_id=%d widget=%d", chatID, widgetID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}
	opt := params.GetOptDef(&params.SendMessage{}, opts...)
	return c.sendMediaInternal(ctx, peer, &tg.InputMediaWidgetID{
		WidgetID: widgetID,
		ChatData: chatData,
	}, caption, opt)
}

// EditInlineWidgetData updates the public or per-chat data of a widget message
// sent through the inline mode of the logged-in bot.
func (c *MessageMethods) EditInlineWidgetData(ctx context.Context, inlineMessageID tg.InputBotInlineMessageIDClass, publicData, chatData string) error {
	c.Log.Debug("EditInlineWidgetData")
	rpc, err := c.inlineEditRPC(ctx, inlineMessageID)
	if err != nil {
		return err
	}
	_, err = rpc.MessagesEditInlineBotMessageWidgetData(ctx, &tg.MessagesEditInlineBotMessageWidgetDataRequest{
		ID:         inlineMessageID,
		PublicData: publicData,
		ChatData:   chatData,
	})
	if err != nil {
		return fmt.Errorf("edit inline widget data: %w", err)
	}
	return nil
}
