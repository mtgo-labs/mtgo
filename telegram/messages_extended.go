package telegram

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// ApproveSuggestedPost approves a suggested post for publishing, optionally
// rescheduling it to scheduleDate (Unix time).
func (c *MessageMethods) ApproveSuggestedPost(ctx context.Context, chatID int64, messageID int32, scheduleDate *int32) error {
	c.Log.Debugf("ApproveSuggestedPost chat_id=%d message_id=%d", chatID, messageID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return fmt.Errorf("resolve peer: %w", err)
	}
	req := &tg.MessagesToggleSuggestedPostApprovalRequest{
		Peer:  peer,
		MsgID: messageID,
	}
	if scheduleDate != nil {
		req.ScheduleDate = *scheduleDate
	}
	_, err = c.Raw().MessagesToggleSuggestedPostApproval(ctx, req)
	return err
}

// DeclineSuggestedPost declines a suggested post, optionally telling the
// sender why through comment.
func (c *MessageMethods) DeclineSuggestedPost(ctx context.Context, chatID int64, messageID int32, comment string) error {
	c.Log.Debugf("DeclineSuggestedPost chat_id=%d message_id=%d", chatID, messageID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return fmt.Errorf("resolve peer: %w", err)
	}
	_, err = c.Raw().MessagesToggleSuggestedPostApproval(ctx, &tg.MessagesToggleSuggestedPostApprovalRequest{
		Peer:          peer,
		MsgID:         messageID,
		Reject:        true,
		RejectComment: comment,
	})
	return err
}

// GetAvailableEffects returns the message effects the account can use. An
// effect is premium-only when its IsPremium flag is set.
func (c *MessageMethods) GetAvailableEffects(ctx context.Context) ([]*types.AvailableEffect, error) {
	c.Log.Debugf("GetAvailableEffects")
	result, err := c.Raw().MessagesGetAvailableEffects(ctx, &tg.MessagesGetAvailableEffectsRequest{})
	if err != nil {
		return nil, fmt.Errorf("get available effects: %w", err)
	}
	effects, ok := result.(*tg.MessagesAvailableEffects)
	if !ok {
		return nil, nil
	}
	parsed := make([]*types.AvailableEffect, 0, len(effects.Effects))
	for _, effect := range effects.Effects {
		if parsedEffect := types.ParseAvailableEffect(effect); parsedEffect != nil {
			parsed = append(parsed, parsedEffect)
		}
	}
	return parsed, nil
}

// ComposeTextWithAI rewrites a text with Telegram's AI assistant: it
// translates it to translateToLanguageCode (an ISO 639-1 code, empty for the
// client's language), restyles it to styleName (for example "poetic"), and
// optionally adds emojis.
func (c *MessageMethods) ComposeTextWithAI(ctx context.Context, text *tg.TextWithEntities, translateToLanguageCode string, styleName string, addEmojis *bool) (*tg.TextWithEntities, error) {
	c.Log.Debugf("ComposeTextWithAI")
	if text == nil {
		return nil, ErrTextRequired
	}
	if translateToLanguageCode == "" {
		translateToLanguageCode = c.config().LangCode
	}
	req := &tg.MessagesComposeMessageWithAiRequest{
		Text:            text,
		TranslateToLang: translateToLanguageCode,
	}
	if styleName != "" {
		req.Tone = &tg.InputAiComposeToneDefault{Tone: styleName}
	}
	if addEmojis != nil {
		req.Emojify = *addEmojis
	}
	result, err := c.Raw().MessagesComposeMessageWithAi(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("compose text with ai: %w", err)
	}
	return result.ResultText, nil
}

// FixTextWithAI proofreads a text with Telegram's AI assistant and returns
// the corrected text.
func (c *MessageMethods) FixTextWithAI(ctx context.Context, text *tg.TextWithEntities) (*tg.TextWithEntities, error) {
	c.Log.Debugf("FixTextWithAI")
	if text == nil {
		return nil, ErrTextRequired
	}
	result, err := c.Raw().MessagesComposeMessageWithAi(ctx, &tg.MessagesComposeMessageWithAiRequest{
		Text:      text,
		Proofread: true,
	})
	if err != nil {
		return nil, fmt.Errorf("fix text with ai: %w", err)
	}
	return result.ResultText, nil
}

// AddPollOption adds an answer option to a poll or quiz that is open to new
// options.
func (c *MessageMethods) AddPollOption(ctx context.Context, chatID int64, messageID int32, option *types.InputPollOption) error {
	c.Log.Debugf("AddPollOption chat_id=%d message_id=%d", chatID, messageID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return fmt.Errorf("resolve peer: %w", err)
	}
	var answer *tg.InputPollAnswer
	if option != nil {
		text, entities, err := c.parseText(option.Text, option.ParseMode)
		if err != nil {
			return fmt.Errorf("parse option: %w", err)
		}
		answer = &tg.InputPollAnswer{Text: &tg.TextWithEntities{Text: text, Entities: entities}}
	}
	_, err = c.Raw().MessagesAddPollAnswer(ctx, &tg.MessagesAddPollAnswerRequest{
		Peer:   peer,
		MsgID:  messageID,
		Answer: answer,
	})
	return err
}

// DeletePollOption removes the answer option whose bytes are option from a
// poll; for text options that is the option text itself.
func (c *MessageMethods) DeletePollOption(ctx context.Context, chatID int64, messageID int32, option string) error {
	c.Log.Debugf("DeletePollOption chat_id=%d message_id=%d", chatID, messageID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return fmt.Errorf("resolve peer: %w", err)
	}
	_, err = c.Raw().MessagesDeletePollAnswer(ctx, &tg.MessagesDeletePollAnswerRequest{
		Peer:   peer,
		MsgID:  messageID,
		Option: []byte(option),
	})
	return err
}

// GetUserPersonalChatMessages returns the latest posts of the personal
// channel linked to a user's profile, newest first. limit caps how many are
// returned (0 returns a full page of 20) and minID / maxID bound the message
// IDs inclusively.
func (c *MessageMethods) GetUserPersonalChatMessages(ctx context.Context, userID int64, limit int, minID int32, maxID int32) ([]*types.Message, error) {
	c.Log.Debugf("GetUserPersonalChatMessages user_id=%d limit=%d", userID, limit)
	user, err := resolveUserID(ctx, c.Client, userID)
	if err != nil {
		return nil, fmt.Errorf("resolve user: %w", err)
	}
	total := listingTotal(limit)

	// The boundaries are inclusive; the API takes them exclusive.
	if minID != 0 {
		minID--
	}
	if maxID != 0 {
		maxID++
	}
	result, err := c.Raw().MessagesGetPersonalChannelHistory(ctx, &tg.MessagesGetPersonalChannelHistoryRequest{
		UserID: user,
		Limit:  int32(pageLimit(total, personalChannelHistoryPageSize)),
		MinID:  minID,
		MaxID:  maxID,
	})
	if err != nil {
		return nil, fmt.Errorf("get personal channel history: %w", err)
	}
	messages, err := extractMessagesFromMessagesClass(result, c)
	if err != nil {
		return nil, err
	}
	return trimListing(messages, total), nil
}

// GetDirectMessagesChatTopicHistory returns the history of one topic of a
// channel's direct-messages group, fetching as many pages as needed to reach
// the limit (0 returns the whole history). The messages come newest first
// unless reverse is set. offset skips that many, and offsetID / offsetDate
// continue from a message. minID and maxID bound the message IDs.
func (c *MessageMethods) GetDirectMessagesChatTopicHistory(ctx context.Context, chatID int64, topicID int64, limit int, offset int, offsetID int32, offsetDate int32, minID int32, maxID int32, reverse bool) ([]*types.Message, error) {
	c.Log.Debugf("GetDirectMessagesChatTopicHistory chat_id=%d topic_id=%d limit=%d", chatID, topicID, limit)
	parent, peer, err := c.resolveDirectMessagesTopic(ctx, chatID, topicID)
	if err != nil {
		return nil, err
	}
	total := listingTotal(limit)
	size := pageLimit(total, chatHistoryPageSize)
	addOffset := offset
	if reverse {
		addOffset = -offset - size
		if offsetID == 0 {
			offsetID = 1
		}
	}
	messages := make([]*types.Message, 0)
	for {
		result, err := c.Raw().MessagesGetSavedHistory(ctx, &tg.MessagesGetSavedHistoryRequest{
			ParentPeer: parent,
			Peer:       peer,
			OffsetID:   offsetID,
			OffsetDate: offsetDate,
			AddOffset:  int32(addOffset),
			Limit:      int32(size),
			MinID:      minID,
			MaxID:      maxID,
		})
		if err != nil {
			return nil, fmt.Errorf("get saved history: %w", err)
		}
		page, err := extractMessagesFromMessagesClass(result, c)
		if err != nil {
			return nil, err
		}
		if len(page) == 0 {
			return messages, nil
		}
		if reverse {
			slices.Reverse(page)
		}
		offsetID = page[len(page)-1].ID
		if reverse {
			offsetID++
		}
		messages = append(messages, page...)
		if len(messages) >= total {
			break
		}
	}
	return trimListing(messages, total), nil
}

// DeleteDirectMessagesChatTopicHistory deletes the history of one topic of a
// channel's direct-messages group and returns how many messages were removed.
// maxID deletes only messages below that ID; minDate and maxDate bound the
// deletion by date.
func (c *MessageMethods) DeleteDirectMessagesChatTopicHistory(ctx context.Context, chatID int64, topicID int64, maxID int32, minDate *time.Time, maxDate *time.Time) (int, error) {
	c.Log.Debugf("DeleteDirectMessagesChatTopicHistory chat_id=%d topic_id=%d", chatID, topicID)
	parent, peer, err := c.resolveDirectMessagesTopic(ctx, chatID, topicID)
	if err != nil {
		return 0, err
	}
	req := &tg.MessagesDeleteSavedHistoryRequest{
		ParentPeer: parent,
		Peer:       peer,
		MaxID:      maxID,
	}
	if minDate != nil {
		req.MinDate = int32(minDate.Unix())
	}
	if maxDate != nil {
		req.MaxDate = int32(maxDate.Unix())
	}
	result, err := c.Raw().MessagesDeleteSavedHistory(ctx, req)
	if err != nil {
		return 0, fmt.Errorf("delete saved history: %w", err)
	}
	return int(result.PTSCount), nil
}

// SetDirectMessagesChatTopicIsMarkedAsUnread marks or unmarks one topic of a
// channel's direct-messages group as unread.
func (c *MessageMethods) SetDirectMessagesChatTopicIsMarkedAsUnread(ctx context.Context, chatID int64, topicID int64, unread bool) error {
	c.Log.Debugf("SetDirectMessagesChatTopicIsMarkedAsUnread chat_id=%d topic_id=%d", chatID, topicID)
	parent, peer, err := c.resolveDirectMessagesTopic(ctx, chatID, topicID)
	if err != nil {
		return err
	}
	_, err = c.Raw().MessagesMarkDialogUnread(ctx, &tg.MessagesMarkDialogUnreadRequest{
		Unread:     unread,
		ParentPeer: parent,
		Peer:       &tg.InputDialogPeer{Peer: peer},
	})
	return err
}

func (c *Client) resolveDirectMessagesTopic(ctx context.Context, chatID, topicID int64) (tg.InputPeerClass, tg.InputPeerClass, error) {
	parent, err := resolvePeer(ctx, c, chatID)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve peer: %w", err)
	}
	topic, err := resolvePeer(ctx, c, topicID)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve topic: %w", err)
	}
	return parent, topic, nil
}

// GetMainWebApp returns the URL of a bot's Main Mini App, the one opened from
// the menu button, in the context of a chat.
func (c *MessageMethods) GetMainWebApp(ctx context.Context, chatID int64, botUserID int64, opts ...*params.WebView) (string, error) {
	c.Log.Debugf("GetMainWebApp chat_id=%d bot=%d", chatID, botUserID)
	peer, bot, opt, err := c.resolveWebAppPeers(ctx, chatID, botUserID, opts)
	if err != nil {
		return "", err
	}
	result, err := c.Raw().MessagesRequestMainWebView(ctx, &tg.MessagesRequestMainWebViewRequest{
		Peer:        peer,
		Bot:         bot,
		StartParam:  opt.StartParam,
		ThemeParams: opt.ThemeParams,
		Platform:    string(c.webViewPlatform(opt)),
		Compact:     opt.Compact,
		Fullscreen:  opt.Fullscreen,
	})
	if err != nil {
		return "", fmt.Errorf("request main web view: %w", err)
	}
	return result.URL, nil
}

// GetWebAppLinkURL returns the URL of a bot's Mini App identified by its
// short name, in the context of a chat. allowWriteAccess lets the Mini App
// send messages on the user's behalf.
func (c *MessageMethods) GetWebAppLinkURL(ctx context.Context, chatID int64, botUserID int64, webAppShortName string, allowWriteAccess bool, opts ...*params.WebView) (string, error) {
	c.Log.Debugf("GetWebAppLinkURL chat_id=%d bot=%d app=%s", chatID, botUserID, webAppShortName)
	peer, bot, opt, err := c.resolveWebAppPeers(ctx, chatID, botUserID, opts)
	if err != nil {
		return "", err
	}
	result, err := c.Raw().MessagesRequestAppWebView(ctx, &tg.MessagesRequestAppWebViewRequest{
		Peer:         peer,
		App:          &tg.InputBotAppShortName{BotID: bot, ShortName: webAppShortName},
		StartParam:   opt.StartParam,
		ThemeParams:  opt.ThemeParams,
		Platform:     string(c.webViewPlatform(opt)),
		WriteAllowed: allowWriteAccess,
		Compact:      opt.Compact,
		Fullscreen:   opt.Fullscreen,
	})
	if err != nil {
		return "", fmt.Errorf("request app web view: %w", err)
	}
	return result.URL, nil
}

// GetWebAppURL returns the URL from which a bot's Mini App is opened: from
// the side menu when url is empty, or from the Mini App itself otherwise.
func (c *MessageMethods) GetWebAppURL(ctx context.Context, botUserID int64, url string, opts ...*params.WebView) (string, error) {
	c.Log.Debugf("GetWebAppURL bot=%d", botUserID)
	bot, err := resolveUserID(ctx, c.Client, botUserID)
	if err != nil {
		return "", fmt.Errorf("resolve bot: %w", err)
	}
	opt := params.GetOptDef(&params.WebView{}, opts...)
	result, err := c.Raw().MessagesRequestSimpleWebView(ctx, &tg.MessagesRequestSimpleWebViewRequest{
		Bot:          bot,
		URL:          url,
		FromSideMenu: url == "",
		Platform:     string(c.webViewPlatform(opt)),
		Compact:      opt.Compact,
		Fullscreen:   opt.Fullscreen,
	})
	if err != nil {
		return "", fmt.Errorf("request simple web view: %w", err)
	}
	return result.URL, nil
}

// OpenWebApp returns the URL a bot's Mini App is opened at from the bot menu
// (when url is empty) or from a keyboard button (when url is set), in the
// context of a chat.
func (c *MessageMethods) OpenWebApp(ctx context.Context, chatID int64, botUserID int64, url string, opts ...*params.WebView) (string, error) {
	c.Log.Debugf("OpenWebApp chat_id=%d bot=%d", chatID, botUserID)
	peer, bot, opt, err := c.resolveWebAppPeers(ctx, chatID, botUserID, opts)
	if err != nil {
		return "", err
	}
	result, err := c.Raw().MessagesRequestWebView(ctx, &tg.MessagesRequestWebViewRequest{
		Peer:        peer,
		Bot:         bot,
		URL:         url,
		FromBotMenu: url == "",
		StartParam:  opt.StartParam,
		ThemeParams: opt.ThemeParams,
		Platform:    string(c.webViewPlatform(opt)),
		ReplyTo:     opt.ReplyTo,
		SendAs:      opt.SendAs,
		Silent:      opt.Silent,
		Compact:     opt.Compact,
		Fullscreen:  opt.Fullscreen,
	})
	if err != nil {
		return "", fmt.Errorf("request web view: %w", err)
	}
	return result.URL, nil
}

func (c *Client) resolveWebAppPeers(ctx context.Context, chatID, botUserID int64, opts []*params.WebView) (tg.InputPeerClass, tg.InputUserClass, *params.WebView, error) {
	peer, err := resolvePeer(ctx, c, chatID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("resolve peer: %w", err)
	}
	bot, err := resolveUserID(ctx, c, botUserID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("resolve bot: %w", err)
	}
	return peer, bot, params.GetOptDef(&params.WebView{}, opts...), nil
}

// webViewPlatform reports the platform to name in web view requests.
func (c *Client) webViewPlatform(opt *params.WebView) types.ClientPlatform {
	if opt.Platform != "" {
		return types.ClientPlatform(opt.Platform)
	}
	return c.config().Device.ClientPlatform
}
