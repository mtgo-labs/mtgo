package telegram

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strings"

	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/telegram/parser"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// toParserMode normalizes and converts a params.ParseMode string to a parser.ParseMode.
// Returns false for default/disabled/empty modes. Returns an error for unknown
// non-empty values (e.g. typos like "HTMl") to surface the mistake immediately.
func toParserMode(mode params.ParseMode) (parser.ParseMode, bool, error) {
	normalized := strings.ToLower(strings.TrimSpace(string(mode)))
	switch normalized {
	case "html":
		return parser.ParseModeHTML, true, nil
	case "markdownv2":
		return parser.ParseModeMarkdown, true, nil
	case "markdown":
		// Bot API parse_mode "Markdown" is the legacy style (*bold*,
		// _italic_, code, pre, links only).
		return parser.ParseModeLegacyMarkdown, true, nil
	case "", "default", "disabled":
		return parser.ParseModeDefault, false, nil
	default:
		return parser.ParseModeDefault, false, fmt.Errorf("unknown parse mode %q (valid: html, markdown, markdownv2, disabled)", mode)
	}
}

// buildReplyTo constructs the reply-to parameter for message sending,
// handling forum topic routing. mirrors the reply-head resolution used by the reference layout:
//   - Explicit ReplyTo takes precedence.
//   - ReplyToMessageID only: simple reply to that message.
//   - MessageThreadID only: send to topic (reply_to_msg_id = top_msg_id = thread).
//   - Both set: reply to message inside topic (reply_to_msg_id = reply, top_msg_id = thread).
func buildReplyTo(replyTo tg.InputReplyToClass, replyToMessageID, messageThreadID int32) tg.InputReplyToClass {
	if replyTo != nil {
		return replyTo
	}
	if replyToMessageID == 0 && messageThreadID == 0 {
		return nil
	}
	msgID := replyToMessageID
	if msgID == 0 {
		msgID = messageThreadID
	}
	rt := &tg.InputReplyToMessage{ReplyToMsgID: msgID}
	if messageThreadID != 0 {
		rt.TopMsgID = messageThreadID
	}
	return rt
}

// parseText resolves the effective parse mode from opts → client default,
// then parses formatted text into plain text + entities.
// Returns an error if the parse mode is unknown.
// If entities are already provided or parse mode is unset, returns text unchanged.
func (c *Client) parseText(text string, optParseMode params.ParseMode) (string, []tg.MessageEntityClass, error) {
	mode := optParseMode
	if mode == "" || mode == params.ParseModeDefault {
		mode = c.cfg.ParseMode
	}
	pm, ok, err := toParserMode(mode)
	if err != nil {
		return "", nil, err
	}
	if !ok {
		return text, nil, nil
	}
	parsed, entities, err := parser.Parse(pm, text)
	if err != nil {
		return "", nil, err
	}
	SortEntities(entities)
	return parsed, entities, nil
}

// SortEntities orders entities by (offset, length, constructor id) — the
// order official clients send them in. Servers accept any order, but
// identical bytes make wire comparisons and deduplication reliable.
func SortEntities(entities []tg.MessageEntityClass) {
	sort.SliceStable(entities, func(i, j int) bool {
		a, b := entities[i], entities[j]
		if entityOffset(a) != entityOffset(b) {
			return entityOffset(a) < entityOffset(b)
		}
		if entityLength(a) != entityLength(b) {
			return entityLength(a) < entityLength(b)
		}
		return a.ConstructorID() < b.ConstructorID()
	})
}

func entityOffset(e tg.MessageEntityClass) int32 {
	v := reflect.Indirect(reflect.ValueOf(e))
	if f := v.FieldByName("Offset"); f.IsValid() && f.Kind() == reflect.Int32 {
		return int32(f.Int())
	}
	return 0
}

func entityLength(e tg.MessageEntityClass) int32 {
	v := reflect.Indirect(reflect.ValueOf(e))
	if f := v.FieldByName("Length"); f.IsValid() && f.Kind() == reflect.Int32 {
		return int32(f.Int())
	}
	return 0
}

// resolveLinkPreview merges the link preview options of one call with the
// client-wide defaults (Config.LinkPreviewOptions). Per-call options win: a
// call's own preview URL shows its preview even when previews are disabled,
// by the same call or by default, as it did before defaults existed. A
// disabled preview never carries a URL.
func resolveLinkPreview(call types.LinkPreviewOptions, defaults *types.LinkPreviewOptions) types.LinkPreviewOptions {
	if call.URL != "" {
		call.IsDisabled = false
	}
	if defaults != nil && call.URL == "" && defaults.IsDisabled {
		call.IsDisabled = true
	}
	if call.IsDisabled {
		return call
	}
	if defaults == nil {
		return call
	}
	if call.URL == "" {
		call.URL = defaults.URL
	}
	if !call.PreferSmallMedia && !call.PreferLargeMedia {
		call.PreferSmallMedia = defaults.PreferSmallMedia
		call.PreferLargeMedia = defaults.PreferLargeMedia
	}
	call.ShowAboveText = call.ShowAboveText || defaults.ShowAboveText
	return call
}

// linkPreviewMedia builds the web-page media that shows the preview URL.
func linkPreviewMedia(preview types.LinkPreviewOptions) *tg.InputMediaWebPage {
	return &tg.InputMediaWebPage{
		URL:             preview.URL,
		ForceLargeMedia: preview.PreferLargeMedia,
		ForceSmallMedia: preview.PreferSmallMedia,
		Optional:        true,
	}
}

// SendMessage sends a plain text message to the specified chat. It is the primary
// method for delivering text and supports optional parameters for reply targets,
// inline keyboards, formatting entities, scheduling, silent delivery, and more.
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - chatID: the target chat or channel (can be a user ID, group ID, or channel ID)
//   - text: the message body (may contain Markdown/HTML if entities are also provided)
//   - opts: optional SendMessage parameters (reply, markup, entities, schedule, etc.)
//
// Returns the sent message on success.
//
// Returns an error if:
//   - the peer cannot be resolved (invalid or inaccessible chatID)
//   - the RPC call fails (flood wait, chat write forbidden, etc.)
//
// Example:
//
//	ctx := context.Background()
//	msg, err := client.SendMessage(ctx, chatID, "Hello, world!")
//	if err != nil {
//	    log.Fatal(err)
//	}
//	fmt.Println(msg.ID)
func (c *MessageMethods) SendMessage(ctx context.Context, chatID int64, text string, opts ...*params.SendMessage) (*types.Message, error) {
	c.Log.Debugf("SendMessage chat_id=%d", chatID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		// The cascade is exhausted. As a last resort for DM replies to
		// never-seen users, inputPeerUserFromMessage lets the server derive
		// the access hash from the replied-to message.
		if len(opts) > 0 && opts[0].ReplyToMessageID != 0 && chatID > 0 {
			opt := opts[0]
			peer = &tg.InputPeerUserFromMessage{
				Peer:   &tg.InputPeerUser{UserID: chatID},
				MsgID:  opt.ReplyToMessageID,
				UserID: chatID,
			}
		} else {
			return nil, fmt.Errorf("resolve peer: %w", err)
		}
	}
	opt := params.GetOptDef(&params.SendMessage{}, opts...)
	preview := resolveLinkPreview(types.LinkPreviewOptions{
		IsDisabled:       opt.DisableWebPagePreview,
		URL:              opt.LinkPreviewURL,
		PreferSmallMedia: opt.LinkPreferSmallMedia,
		PreferLargeMedia: opt.LinkPreferLargeMedia,
		ShowAboveText:    opt.InvertMedia || opt.ShowCaptionAboveMedia,
	}, c.LinkPreviewOptions())
	// A rich message cannot travel as web-page media, so it does not take the
	// default preview URL.
	if opt.RichMessage != nil && opt.LinkPreviewURL == "" {
		preview.URL = ""
	}

	// Parse formatted text when no pre-built entities are provided.
	sendText := text
	var parsedEntities []tg.MessageEntityClass
	if len(opt.Entities) == 0 {
		parsed, entities, err := c.parseText(text, opt.ParseMode)
		if err != nil {
			return nil, fmt.Errorf("parse text: %w", err)
		}
		sendText = parsed
		parsedEntities = entities
	}

	var flags tg.Fields
	if preview.IsDisabled {
		flags.Set(1)
	}
	if opt.Silent || opt.DisableNotification {
		flags.Set(5)
	}
	if opt.Background {
		flags.Set(6)
	}
	if opt.ClearDraft {
		flags.Set(7)
	}
	if opt.NoForwards {
		flags.Set(14)
	}
	if preview.ShowAboveText {
		flags.Set(16)
	}

	replyTo := buildReplyTo(opt.ReplyTo, opt.ReplyToMessageID, opt.MessageThreadID)
	if replyTo != nil {
		flags.Set(0)
	}
	if opt.ReplyMarkup != nil {
		flags.Set(2)
	}
	entities := opt.Entities
	if len(entities) == 0 {
		entities = parsedEntities
	}
	if len(entities) > 0 {
		SortEntities(entities)
		flags.Set(3)
	}

	// An ephemeral message goes through its own request. One with a preview
	// URL is sent by the media path below, which takes the same turn.
	if opt.Ephemeral != nil && preview.URL == "" {
		ephemeralOpt := *opt
		ephemeralOpt.InvertMedia = preview.ShowAboveText
		return c.sendEphemeralMessage(ctx, peer, nil, sendText, entities, &ephemeralOpt)
	}

	// A preview URL turns the text into a web-page media message.
	if preview.URL != "" {
		// The text is already parsed; hand over its entities so the media
		// path does not parse again.
		mediaOpt := *opt
		mediaOpt.ParseMode = params.ParseModeDisabled
		mediaOpt.Entities = entities
		mediaOpt.InvertMedia = preview.ShowAboveText
		return c.sendMediaInternal(ctx, peer, linkPreviewMedia(preview), sendText, &mediaOpt)
	}
	if opt.SendAs != nil {
		flags |= (1 << 13)
	}
	if opt.RichMessage != nil {
		flags.Set(23)
	}

	req := &tg.MessagesSendMessageRequest{
		Flags:       flags,
		Silent:      opt.Silent || opt.DisableNotification,
		Background:  opt.Background,
		ClearDraft:  opt.ClearDraft,
		Noforwards:  opt.NoForwards,
		InvertMedia: preview.ShowAboveText,
		Peer:        peer,
		ReplyTo:     replyTo,
		Message:     sendText,
		RandomID:    c.RandomID(),
		ReplyMarkup: opt.ReplyMarkup,
		Entities:    entities,
	}
	if opt.ScheduleDate != nil {
		req.ScheduleDate = *opt.ScheduleDate
	}
	if opt.EffectID != nil {
		req.Effect = *opt.EffectID
	}
	if opt.SendAs != nil {
		req.SendAs = opt.SendAs
	}
	if opt.RichMessage != nil {
		req.RichMessage = opt.RichMessage
	}

	rpc := c.Raw()
	result, err := rpc.MessagesSendMessage(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("send message: %w", err)
	}

	return extractSingleMessage(result, c.Client, peer)
}

// ForwardMessages forwards one or more messages from a source chat to a destination
// chat. Unlike copy, forwarded messages retain a reference to the original sender
// unless DropAuthor is set.
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - chatID: the destination chat where messages will appear
//   - fromChatID: the source chat containing the original messages
//   - messageIDs: the IDs of the messages to forward
//   - opts: optional ForwardMessages parameters (silent, drop author, drop captions, etc.)
//
// Returns the resulting forwarded messages on success.
//
// Returns an error if:
//   - either peer cannot be resolved
//   - the RPC call fails (no forward permission, message deleted, etc.)
//
// Example:
//
//	ctx := context.Background()
//	msgs, err := client.ForwardMessages(ctx, destChatID, srcChatID, []int32{42, 43})
//	if err != nil {
//	    log.Fatal(err)
//	}
//	for _, m := range msgs {
//	    fmt.Println("forwarded:", m.ID)
//	}
func (c *MessageMethods) ForwardMessages(ctx context.Context, chatID int64, fromChatID int64, messageIDs []int32, opts ...*params.ForwardMessages) ([]*types.Message, error) {
	c.Log.Debugf("ForwardMessages to=%d from=%d count=%d", chatID, fromChatID, len(messageIDs))
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}

	fromPeer, err := resolvePeer(ctx, c.Client, fromChatID)
	if err != nil {
		return nil, fmt.Errorf("resolve from peer: %w", err)
	}

	opt := params.GetOptDef(&params.ForwardMessages{}, opts...)

	randomIDs := make([]int64, len(messageIDs))
	for i := range randomIDs {
		randomIDs[i] = c.RandomID()
	}

	// Flags are derived from the struct fields via SetFlags: drop_author is
	// flags.11, drop_media_captions is flags.12. Never hand-set these bits:
	// bit 8 is with_my_score and bit 9 is top_msg_id, which would leak onto
	// the wire because Encode's SetFlags pass can only OR bits, never clear.
	req := &tg.MessagesForwardMessagesRequest{
		Silent:            opt.DisableNotification,
		DropAuthor:        opt.DropAuthor,
		DropMediaCaptions: opt.DropMediaCaptions,
		Noforwards:        opt.NoForwards,
		FromPeer:          fromPeer,
		ID:                messageIDs,
		RandomID:          randomIDs,
		ToPeer:            peer,
	}
	if opt.ScheduleDate != nil {
		req.ScheduleDate = *opt.ScheduleDate
	}
	req.SetFlags()

	rpc := c.Raw()
	result, err := rpc.MessagesForwardMessages(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("forward messages: %w", err)
	}
	return extractMessages(result, c)
}

// DeleteMessages removes the specified messages from a chat. By default (when
// opts is omitted or nil), messages are revoked (deleted for all participants).
// Pass &params.DeleteMessages{Revoke: false} to delete only the local copy.
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - chatID: the chat from which messages should be deleted
//   - messageIDs: the IDs of the messages to delete
//   - opts: optional DeleteMessages parameters (defaults to Revoke: true)
//
// Returns the number of affected pts (position tracking state) on success.
//
// Returns an error if:
//   - the peer cannot be resolved
//   - the RPC call fails (no delete permission, message already gone, etc.)
//
// Example:
//
//	ctx := context.Background()
//	pts, err := client.DeleteMessages(ctx, chatID, []int32{100, 101})
//	if err != nil {
//	    log.Fatal(err)
//	}
//	fmt.Println("affected pts:", pts)
func (c *MessageMethods) DeleteMessages(ctx context.Context, chatID int64, messageIDs []int32, opts ...*params.DeleteMessages) (int, error) {
	c.Log.Debugf("DeleteMessages chat_id=%d count=%d", chatID, len(messageIDs))
	opt := params.GetOptDef(&params.DeleteMessages{Revoke: true}, opts...)

	_, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return 0, fmt.Errorf("resolve peer: %w", err)
	}

	rpc := c.Raw()
	affected, err := rpc.MessagesDeleteMessages(ctx, &tg.MessagesDeleteMessagesRequest{
		Revoke: opt.Revoke,
		ID:     messageIDs,
	})
	if err != nil {
		return 0, err
	}
	return int(affected.PTSCount), nil
}

// EditMessageText modifies the text content of an existing message. Supports updating
// the message body, formatting entities, inline keyboard, and scheduling.
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - chatID: the chat containing the message to edit
//   - messageID: the ID of the message to edit
//   - text: the new text content for the message
//   - opts: optional EditMessage parameters (entities, reply markup, schedule, etc.)
//
// Returns the edited message on success.
//
// Returns an error if:
//   - the peer cannot be resolved
//   - the message does not exist or is too old to edit
//   - the RPC call fails
//
// Example:
//
//	ctx := context.Background()
//	edited, err := client.EditMessageText(ctx, chatID, 42, "updated text")
//	if err != nil {
//	    log.Fatal(err)
//	}
//	fmt.Println("edited message:", edited.ID)
func (c *MessageMethods) EditMessageText(ctx context.Context, chatID int64, messageID int32, text string, opts ...*params.EditMessage) (*types.Message, error) {
	c.Log.Debugf("EditMessageText chat_id=%d msg_id=%d", chatID, messageID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}

	opt := params.GetOptDef(&params.EditMessage{}, opts...)
	preview := resolveLinkPreview(types.LinkPreviewOptions{
		IsDisabled:       opt.DisableWebPagePreview,
		URL:              opt.LinkPreviewURL,
		PreferSmallMedia: opt.LinkPreferSmallMedia,
		PreferLargeMedia: opt.LinkPreferLargeMedia,
		ShowAboveText:    opt.InvertMedia,
	}, c.LinkPreviewOptions())

	// Parse formatted text when no pre-built entities are provided.
	sendText := text
	var parsedEntities []tg.MessageEntityClass
	if len(opt.Entities) == 0 {
		parsed, entities, err := c.parseText(text, opt.ParseMode)
		if err != nil {
			return nil, fmt.Errorf("parse text: %w", err)
		}
		sendText = parsed
		parsedEntities = entities
	}

	var flags tg.Fields
	if preview.IsDisabled {
		flags.Set(1)
	}
	if opt.ReplyMarkup != nil {
		flags.Set(2)
	}
	entities := opt.Entities
	if len(entities) == 0 {
		entities = parsedEntities
	}
	if len(entities) > 0 {
		SortEntities(entities)
		flags.Set(3)
	}
	if sendText != "" {
		flags.Set(11)
	}
	if preview.ShowAboveText {
		flags.Set(16)
	}
	if opt.RichMessage != nil {
		flags.Set(23)
	}

	req := &tg.MessagesEditMessageRequest{
		Flags:       flags,
		InvertMedia: preview.ShowAboveText,
		Peer:        peer,
		ID:          messageID,
		Message:     sendText,
		ReplyMarkup: opt.ReplyMarkup,
		Entities:    entities,
	}
	if opt.RichMessage != nil {
		req.RichMessage = opt.RichMessage
	} else if opt.LinkPreviewURL != "" && preview.URL != "" {
		// Only a URL given for this edit is attached. The default URL is not:
		// the target may be a photo or document whose caption is being
		// edited, and Media would ask the server to replace it.
		req.Media = linkPreviewMedia(preview)
		req.Flags.Set(14)
	}
	if opt.ScheduleDate != nil {
		req.ScheduleDate = *opt.ScheduleDate
	}

	rpc := c.Raw()
	result, err := rpc.MessagesEditMessage(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("edit message: %w", err)
	}
	return extractSingleMessage(result, c.Client, peer)
}

// GetMessages retrieves one or more messages by their IDs from a specific chat.
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - chatID: the chat that contains the requested messages
//   - messageIDs: the IDs of the messages to retrieve
//
// Returns the requested messages on success.
//
// Returns an error if:
//   - the RPC call fails (message not found, no access, etc.)
//
// Example:
//
//	ctx := context.Background()
//	msgs, err := client.GetMessages(ctx, chatID, []int32{100, 101})
//	if err != nil {
//	    log.Fatal(err)
//	}
//	for _, m := range msgs {
//	    fmt.Println(m.ID, m.Text)
//	}
func (c *MessageMethods) GetMessages(ctx context.Context, chatID int64, messageIDs []int32) ([]*types.Message, error) {
	c.Log.Debugf("GetMessages chat_id=%d count=%d", chatID, len(messageIDs))
	ids := make([]tg.InputMessageClass, len(messageIDs))
	for i, id := range messageIDs {
		ids[i] = &tg.InputMessageID{ID: id}
	}

	rpc := c.Raw()
	var result tg.MessagesClass
	var err error
	peer, peerErr := resolvePeer(ctx, c.Client, chatID)
	if peerErr != nil {
		peer, peerErr = c.ResolvePeer(ctx, chatID)
		if peerErr != nil {
			// Never fall through to the peer-less messages.getMessages with an
			// unresolved chat: the server answers with empty MessageEmpty
			// placeholders, which callers cannot distinguish from real
			// "message has no media" results. Surface the resolution failure.
			return nil, fmt.Errorf("get messages: resolve chat %d: %w", chatID, peerErr)
		}
	}
	if ch, ok := peer.(*tg.InputPeerChannel); ok {
		result, err = rpc.ChannelsGetMessages(ctx, &tg.ChannelsGetMessagesRequest{
			Channel: &tg.InputChannel{ChannelID: ch.ChannelID, AccessHash: ch.AccessHash},
			ID:      ids,
		})
	} else {
		result, err = rpc.MessagesGetMessages(ctx, &tg.MessagesGetMessagesRequest{ID: ids})
	}
	if err != nil {
		return nil, fmt.Errorf("get messages: %w", err)
	}
	return extractMessagesFromMessagesClass(result, c)
}

// GetChatHistory retrieves messages from the history of a chat, fetching as
// many pages as needed to reach the limit. The messages come in reverse
// chronological order, oldest first with the Reverse option. Use offsetID=0 to
// start from the most recent messages.
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - chatID: the chat whose history to retrieve
//   - limit: maximum number of messages to return; 0 returns the whole history
//   - offsetID: message ID to start from; use 0 for the newest messages
//   - opts: optional offset, date and ID boundaries, and reading order
//
// Returns the messages on success.
//
// Returns an error if:
//   - the peer cannot be resolved
//   - an RPC call fails
//
// Example:
//
//	ctx := context.Background()
//	msgs, err := client.GetChatHistory(ctx, chatID, 50, 0)
//	if err != nil {
//	    log.Fatal(err)
//	}
//	for _, m := range msgs {
//		fmt.Println(m.ID, m.Text)
//	}
func (c *MessageMethods) GetChatHistory(ctx context.Context, chatID int64, limit int, offsetID int32, opts ...*params.GetChatHistory) ([]*types.Message, error) {
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}
	opt := params.GetOptDef(&params.GetChatHistory{}, opts...)

	total := listingTotal(limit)
	size := pageLimit(total, chatHistoryPageSize)

	// The boundaries are inclusive; the API takes them exclusive.
	var minID, maxID int32
	if opt.MinID != 0 {
		minID = opt.MinID - 1
	}
	if opt.MaxID != 0 {
		maxID = opt.MaxID + 1
	}
	addOffset := opt.Offset
	if opt.Reverse {
		addOffset -= size
		if offsetID == 0 {
			offsetID = 1
			if minID != 0 {
				offsetID = minID
			}
		}
	} else if offsetID == 0 {
		offsetID = maxID
	}

	messages := make([]*types.Message, 0)
	for {
		result, err := c.Raw().MessagesGetHistory(ctx, &tg.MessagesGetHistoryRequest{
			Peer:       peer,
			OffsetID:   offsetID,
			OffsetDate: opt.OffsetDate,
			AddOffset:  int32(addOffset),
			Limit:      int32(size),
			MaxID:      maxID,
			MinID:      minID,
		})
		if err != nil {
			return nil, fmt.Errorf("get history: %w", err)
		}
		page, err := extractMessagesFromMessagesClass(result, c)
		if err != nil {
			return nil, err
		}
		if len(page) == 0 {
			return messages, nil
		}
		if opt.Reverse {
			slices.Reverse(page)
		}
		offsetID = page[len(page)-1].ID
		if opt.Reverse {
			offsetID++
		}
		messages = append(messages, page...)
		if len(messages) >= total {
			break
		}
	}
	return trimListing(messages, total), nil
}

// SendMedia sends a media-attached message (photo, document, video, etc.) to the
// specified chat. The media must already be represented as an InputMediaClass
// (e.g. from an upload or a file reference).
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - chatID: the target chat
//   - media: the media object to send (photo, document, video, etc.)
//   - caption: optional caption text for the media
//   - opts: optional SendMessage parameters (reply, silent, schedule, etc.)
//
// Returns the sent message on success.
//
// Returns an error if:
//   - the peer cannot be resolved
//   - the media upload or RPC call fails
//
// Example:
//
//	ctx := context.Background()
//	photo := &tg.InputMediaPhoto{ID: &tg.InputPhotoTL{ID: photoID}}
//	msg, err := client.SendMedia(ctx, chatID, photo, "check this out")
//	if err != nil {
//	    log.Fatal(err)
//	}
//	fmt.Println(msg.ID)
func (c *MessageMethods) SendMedia(ctx context.Context, chatID int64, media tg.InputMediaClass, caption string, opts ...*params.SendMessage) (*types.Message, error) {
	c.Log.Debugf("SendMedia chat_id=%d", chatID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		peer, err = c.ResolvePeer(ctx, chatID)
		if err != nil {
			return nil, fmt.Errorf("resolve peer: %w", err)
		}
	} else if c.IsBot() {
		peer, err = c.peersManager().EnsureUsable(ctx, peer)
		if err != nil {
			return nil, fmt.Errorf("resolve peer: %w", err)
		}
	}
	opt := params.GetOptDef(&params.SendMessage{}, opts...)
	return c.sendMediaInternal(ctx, peer, media, caption, opt)
}

func (c *Client) sendMediaInternal(ctx context.Context, peer tg.InputPeerClass, media tg.InputMediaClass, caption string, opt *params.SendMessage) (*types.Message, error) {
	// Parse formatted caption when no pre-built entities are provided.
	sendCaption := caption
	var parsedEntities []tg.MessageEntityClass
	if len(opt.Entities) == 0 {
		parsed, entities, err := c.parseText(caption, opt.ParseMode)
		if err != nil {
			return nil, fmt.Errorf("parse caption: %w", err)
		}
		sendCaption = parsed
		parsedEntities = entities
	}

	var flags tg.Fields
	if opt.DisableNotification || opt.Silent {
		flags.Set(5)
	}
	if opt.Background {
		flags.Set(6)
	}
	if opt.ClearDraft {
		flags.Set(7)
	}
	if opt.NoForwards {
		flags.Set(14)
	}
	if opt.InvertMedia {
		flags.Set(16)
	}

	replyTo := buildReplyTo(opt.ReplyTo, opt.ReplyToMessageID, opt.MessageThreadID)
	if replyTo != nil {
		flags.Set(0)
	}
	if opt.ReplyMarkup != nil {
		flags |= (1 << 2)
	}
	entities := opt.Entities
	if len(entities) == 0 {
		entities = parsedEntities
	}
	if len(entities) > 0 {
		SortEntities(entities)
		flags |= (1 << 3)
	}

	// An ephemeral message is sent through its own request, media included.
	if opt.Ephemeral != nil {
		return c.sendEphemeralMessage(ctx, peer, media, sendCaption, entities, opt)
	}

	req := &tg.MessagesSendMediaRequest{
		Flags:       flags,
		Silent:      opt.Silent || opt.DisableNotification,
		Background:  opt.Background,
		ClearDraft:  opt.ClearDraft,
		Noforwards:  opt.NoForwards,
		InvertMedia: opt.InvertMedia,
		Peer:        peer,
		ReplyTo:     replyTo,
		Media:       media,
		RandomID:    c.RandomID(),
		Message:     sendCaption,
		ReplyMarkup: opt.ReplyMarkup,
		Entities:    entities,
		SendAs:      opt.SendAs,
	}
	if opt.ScheduleDate != nil {
		req.ScheduleDate = *opt.ScheduleDate
	}
	if opt.EffectID != nil {
		req.Effect = *opt.EffectID
	}

	rpc := c.Raw()
	result, err := rpc.MessagesSendMedia(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("send media: %w", err)
	}
	return extractSingleMessage(result, c, peer)
}

func extractSingleMessage(result tg.UpdatesClass, binder *Client, peer tg.InputPeerClass) (*types.Message, error) {
	switch v := result.(type) {
	case *tg.Updates:
		pm := types.NewPeerMapFromClasses(v.Users, v.Chats)
		for _, u := range v.Updates {
			switch upd := u.(type) {
			case *tg.UpdateNewMessage:
				m := types.ParseMessage(upd.Message, pm)
				if m != nil {
					m.SetBinder(binder)
				}
				return m, nil
			case *tg.UpdateNewChannelMessage:
				m := types.ParseMessage(upd.Message, pm)
				if m != nil {
					m.SetBinder(binder)
				}
				return m, nil
			case *tg.UpdateEditMessage:
				m := types.ParseMessage(upd.Message, pm)
				if m != nil {
					m.SetBinder(binder)
				}
				return m, nil
			case *tg.UpdateEditChannelMessage:
				m := types.ParseMessage(upd.Message, pm)
				if m != nil {
					m.SetBinder(binder)
				}
				return m, nil
			case *tg.UpdateNewEphemeralMessage:
				m := types.ParseEphemeralMessage(upd.Message, pm)
				if m != nil {
					m.SetBinder(binder)
				}
				return m, nil
			case *tg.UpdateEditEphemeralMessage:
				m := types.ParseEphemeralMessage(upd.Message, pm)
				if m != nil {
					m.SetBinder(binder)
				}
				return m, nil
			}
		}
		return nil, ErrNoMessageUpdates
	case *tg.UpdateShort:
		pm := &types.PeerMap{
			Users:    make(map[int64]*tg.User),
			Chats:    make(map[int64]*tg.Chat),
			Channels: make(map[int64]*tg.Channel),
		}
		if upd, ok := v.Update.(*tg.UpdateNewMessage); ok {
			m := types.ParseMessage(upd.Message, pm)
			if m != nil {
				m.SetBinder(binder)
			}
			return m, nil
		}
		if upd, ok := v.Update.(*tg.UpdateEditMessage); ok {
			m := types.ParseMessage(upd.Message, pm)
			if m != nil {
				m.SetBinder(binder)
			}
			return m, nil
		}
		return nil, ErrNoMessageShort
	case *tg.UpdateShortSentMessage:
		if peer == nil {
			// Gift and payment RPCs carry no destination peer, so a short
			// response cannot name the chat. Return the context-free message
			// those callers always received instead of failing the call.
			message := types.ParseMessage(&tg.Message{
				ID:        v.ID,
				Date:      v.Date,
				Out:       v.Out,
				Media:     v.Media,
				Entities:  v.Entities,
				TTLPeriod: v.TTLPeriod,
			}, nil)
			message.SetBinder(binder)
			return message, nil
		}
		var destination tg.PeerClass
		switch p := peer.(type) {
		case *tg.InputPeerUser:
			destination = &tg.PeerUser{UserID: p.UserID}
		case *tg.InputPeerUserFromMessage:
			destination = &tg.PeerUser{UserID: p.UserID}
		case *tg.InputPeerChat:
			destination = &tg.PeerChat{ChatID: p.ChatID}
		case *tg.InputPeerChannel:
			destination = &tg.PeerChannel{ChannelID: p.ChannelID}
		case *tg.InputPeerChannelFromMessage:
			destination = &tg.PeerChannel{ChannelID: p.ChannelID}
		case *tg.InputPeerSelf:
			me := binder.Me()
			if me == nil {
				return nil, fmt.Errorf("short sent message to %T: authenticated user unavailable", peer)
			}
			destination = &tg.PeerUser{UserID: me.ID}
		default:
			return nil, fmt.Errorf("short sent message has no destination peer: %T", peer)
		}
		message := types.ParseMessage(&tg.Message{
			ID:        v.ID,
			PeerID:    destination,
			Date:      v.Date,
			Out:       v.Out,
			Media:     v.Media,
			Entities:  v.Entities,
			TTLPeriod: v.TTLPeriod,
		}, nil)
		message.SetBinder(binder)
		return message, nil
	default:
		return nil, fmt.Errorf("unexpected updates type %T", result)
	}
}

func extractMessages(result tg.UpdatesClass, binder types.MessageBinder) ([]*types.Message, error) {
	switch v := result.(type) {
	case *tg.Updates:
		pm := types.NewPeerMapFromClasses(v.Users, v.Chats)
		msgs := make([]*types.Message, 0, len(v.Updates))
		for _, u := range v.Updates {
			switch upd := u.(type) {
			case *tg.UpdateNewMessage:
				if m := types.ParseMessage(upd.Message, pm); m != nil {
					m.SetBinder(binder)
					msgs = append(msgs, m)
				}
			case *tg.UpdateNewChannelMessage:
				if m := types.ParseMessage(upd.Message, pm); m != nil {
					m.SetBinder(binder)
					msgs = append(msgs, m)
				}
			}
		}
		return msgs, nil
	default:
		return nil, fmt.Errorf("unexpected updates type %T", result)
	}
}

func extractMessagesFromMessagesClass(result tg.MessagesClass, binder types.MessageBinder) ([]*types.Message, error) {
	switch v := result.(type) {
	case *tg.MessagesMessages:
		return parseMessageClasses(v.Messages, types.NewPeerMapFromClasses(v.Users, v.Chats), binder), nil
	case *tg.MessagesMessagesSlice:
		return parseMessageClasses(v.Messages, types.NewPeerMapFromClasses(v.Users, v.Chats), binder), nil
	case *tg.MessagesChannelMessages:
		return parseMessageClasses(v.Messages, types.NewPeerMapFromClasses(v.Users, v.Chats), binder), nil
	case *tg.MessagesMessagesNotModified:
		return nil, nil
	default:
		return nil, fmt.Errorf("unexpected messages type %T", result)
	}
}

func parseMessageClasses(messages []tg.MessageClass, pm *types.PeerMap, binder types.MessageBinder) []*types.Message {
	result := make([]*types.Message, 0, len(messages))
	for _, m := range messages {
		if parsed := types.ParseMessage(m, pm); parsed != nil {
			parsed.SetBinder(binder)
			result = append(result, parsed)
		}
	}
	return result
}

// GetMediaGroup retrieves all messages belonging to the same album (grouped media)
// as the specified message. If the message is not part of a group, returns it alone.
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - chatID: the chat containing the grouped message
//   - messageID: the ID of any message in the media group
//
// Returns all messages in the album on success.
//
// Returns an error if:
//   - the message does not exist
//   - the RPC calls fail
//
// Example:
//
//	ctx := context.Background()
//	album, err := client.GetMediaGroup(ctx, chatID, 55)
//	if err != nil {
//	    log.Fatal(err)
//	}
//	for _, m := range album {
//	    fmt.Println("album item:", m.ID)
//	}
func (c *MessageMethods) GetMediaGroup(ctx context.Context, chatID int64, messageID int32) ([]*types.Message, error) {
	msgs, err := c.GetMessages(ctx, chatID, []int32{messageID})
	if err != nil {
		return nil, err
	}
	if len(msgs) == 0 {
		return nil, ErrNoMessage
	}
	groupedID := msgs[0].GroupedID
	if groupedID == 0 {
		return msgs, nil
	}
	history, err := c.GetChatHistory(ctx, chatID, 10, 0)
	if err != nil {
		return nil, err
	}
	group := make([]*types.Message, 0, len(history))
	for _, m := range history {
		if m.GroupedID == groupedID {
			group = append(group, m)
		}
	}
	if len(group) == 0 {
		return msgs, nil
	}
	return group, nil
}

// GetChatHistoryCount returns the total number of messages in the specified chat.
// It performs a minimal history request (limit=1) to extract the total count from
// the server response.
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - chatID: the chat to count messages in
//
// Returns the total message count on success.
//
// Returns an error if:
//   - the peer cannot be resolved
//   - the RPC call fails
func (c *MessageMethods) GetChatHistoryCount(ctx context.Context, chatID int64) (int, error) {
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return 0, fmt.Errorf("resolve peer: %w", err)
	}
	rpc := c.Raw()
	result, err := rpc.MessagesGetHistory(ctx, &tg.MessagesGetHistoryRequest{
		Peer:  peer,
		Limit: 1,
	})
	if err != nil {
		return 0, err
	}
	switch v := result.(type) {
	case *tg.MessagesMessagesSlice:
		return int(v.Count), nil
	case *tg.MessagesChannelMessages:
		return int(v.Count), nil
	case *tg.MessagesMessages:
		return len(v.Messages), nil
	default:
		return 0, fmt.Errorf("unexpected messages type %T", result)
	}
}

// ForwardMediaGroup forwards a group of media messages (an album) from one chat to another.
// It delegates to ForwardMessages, which handles the grouped forwarding transparently.
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - chatID: the destination chat
//   - fromChatID: the source chat containing the album
//   - messageIDs: the IDs of all messages in the album
//   - opts: optional ForwardMessages parameters
//
// Returns the forwarded messages on success.
//
// Returns an error if the underlying ForwardMessages call fails.
func (c *MessageMethods) ForwardMediaGroup(ctx context.Context, chatID int64, fromChatID int64, messageIDs []int32, opts ...*params.ForwardMessages) ([]*types.Message, error) {
	return c.ForwardMessages(ctx, chatID, fromChatID, messageIDs, opts...)
}

// SendMediaGroup sends an album of media items (multiple photos, videos, or documents)
// as a single grouped message to the specified chat.
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - chatID: the target chat
//   - items: the media items to send as a group (each wrapped in InputSingleMedia)
//   - opts: optional SendMessage parameters (silent, background, reply, schedule, etc.)
//
// Returns the sent messages on success.
//
// Returns an error if:
//   - the peer cannot be resolved
//   - the RPC call fails
func (c *MessageMethods) SendMediaGroup(ctx context.Context, chatID int64, items []*tg.InputSingleMedia, opts ...*params.SendMessage) ([]*types.Message, error) {
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}
	opt := params.GetOptDef(&params.SendMessage{}, opts...)

	var flags tg.Fields
	if opt.Silent || opt.DisableNotification {
		flags.Set(5)
	}
	if opt.Background {
		flags.Set(6)
	}
	if opt.ClearDraft {
		flags.Set(7)
	}
	if opt.NoForwards {
		flags.Set(14)
	}
	if opt.InvertMedia {
		flags.Set(16)
	}

	var replyTo tg.InputReplyToClass
	if opt.ReplyTo != nil {
		flags.Set(0)
		replyTo = opt.ReplyTo
	} else if opt.ReplyToMessageID != 0 {
		flags.Set(0)
		replyTo = &tg.InputReplyToMessage{ReplyToMsgID: opt.ReplyToMessageID}
	}
	if opt.SendAs != nil {
		flags.Set(13)
	}
	if opt.EffectID != nil {
		flags.Set(18)
	}

	rpc := c.Raw()
	req := &tg.MessagesSendMultiMediaRequest{
		Flags:       flags,
		Silent:      opt.Silent || opt.DisableNotification,
		Background:  opt.Background,
		ClearDraft:  opt.ClearDraft,
		Noforwards:  opt.NoForwards,
		InvertMedia: opt.InvertMedia,
		Peer:        peer,
		ReplyTo:     replyTo,
		MultiMedia:  items,
		SendAs:      opt.SendAs,
	}
	if opt.ScheduleDate != nil {
		req.ScheduleDate = *opt.ScheduleDate
	}
	if opt.EffectID != nil {
		req.Effect = *opt.EffectID
	}
	result, err := rpc.MessagesSendMultiMedia(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("send multi media: %w", err)
	}
	return extractMessages(result, c)
}

// DeleteChatHistory deletes the entire message history of a chat for the current user.
// When revoke is true, messages are also deleted for all other participants (if permitted).
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - chatID: the chat whose history should be cleared
//   - maxID: delete all messages up to and including this ID; use 0 to delete all
//   - revoke: when true, delete for all participants rather than just locally
//
// Returns the pts count of affected changes on success.
//
// Returns an error if:
//   - the peer cannot be resolved
//   - the RPC call fails (insufficient permissions, etc.)
func (c *MessageMethods) DeleteChatHistory(ctx context.Context, chatID int64, maxID int32, revoke bool) (int, error) {
	c.Log.Debugf("DeleteChatHistory chat_id=%d", chatID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return 0, fmt.Errorf("resolve peer: %w", err)
	}
	rpc := c.Raw()
	result, err := rpc.MessagesDeleteHistory(ctx, &tg.MessagesDeleteHistoryRequest{
		Revoke: revoke,
		Peer:   peer,
		MaxID:  maxID,
	})
	if err != nil {
		return 0, err
	}
	return int(result.PTSCount), nil
}
