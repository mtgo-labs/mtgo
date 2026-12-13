package telegram

import (
	"context"
	"fmt"

	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// SendChecklist sends a checklist message: a titled list of tasks that
// members of the chat can append to or tick off when the checklist allows it.
// Task texts are formatted with each task's ParseMode, the title with the
// client's default one.
func (c *MessageMethods) SendChecklist(ctx context.Context, chatID int64, checklist *types.InputChecklist, opts ...*params.SendChecklist) (*types.Message, error) {
	c.Log.Debugf("SendChecklist chat_id=%d", chatID)
	if checklist == nil {
		return nil, ErrChecklistRequired
	}
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}
	media, err := c.buildChecklistMedia(ctx, checklist)
	if err != nil {
		return nil, err
	}
	opt := params.GetOptDef(&params.SendChecklist{}, opts...)
	return c.sendMediaInternal(ctx, peer, media, "", opt.ToSendMsg())
}

// EditMessageChecklist replaces the title and tasks of a checklist message,
// and optionally its reply markup.
func (c *MessageMethods) EditMessageChecklist(ctx context.Context, chatID int64, messageID int32, checklist *types.InputChecklist, opts ...*params.EditMessage) (*types.Message, error) {
	c.Log.Debugf("EditMessageChecklist chat_id=%d message_id=%d", chatID, messageID)
	if checklist == nil {
		return nil, ErrChecklistRequired
	}
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}
	media, err := c.buildChecklistMedia(ctx, checklist)
	if err != nil {
		return nil, err
	}
	opt := params.GetOptDef(&params.EditMessage{}, opts...)
	req := &tg.MessagesEditMessageRequest{
		Peer:        peer,
		ID:          messageID,
		Media:       media,
		ReplyMarkup: opt.ReplyMarkup,
	}
	if opt.InvertMedia {
		req.InvertMedia = true
	}
	result, err := c.Raw().MessagesEditMessage(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("edit message checklist: %w", err)
	}
	return extractSingleMessage(result, c.Client, peer)
}

// buildChecklistMedia turns a checklist into the input media that carries it.
func (c *Client) buildChecklistMedia(ctx context.Context, checklist *types.InputChecklist) (*tg.InputMediaTodo, error) {
	title, entities, err := c.parseText(checklist.Title, "")
	if err != nil {
		return nil, fmt.Errorf("parse checklist title: %w", err)
	}
	todo := &tg.TodoList{
		OthersCanAppend:   checklist.OthersCanAppend,
		OthersCanComplete: checklist.OthersCanComplete,
		Title:             &tg.TextWithEntities{Text: title, Entities: entities},
	}
	for i, task := range checklist.Tasks {
		if len(task.Entities) > 0 {
			return nil, ErrChecklistTaskEntities
		}
		text, entities, err := c.parseText(task.Text, params.ParseMode(task.ParseMode))
		if err != nil {
			return nil, fmt.Errorf("parse checklist task %d: %w", i, err)
		}
		todo.List = append(todo.List, &tg.TodoItem{
			ID:    task.ID,
			Title: &tg.TextWithEntities{Text: text, Entities: entities},
		})
	}
	return &tg.InputMediaTodo{Todo: todo}, nil
}

// PaidMediaItem is one photo or video of the album SendPaidMedia sends.
type PaidMediaItem struct {
	// File is the media to send: a local file, a URL, or an uploaded file's ID.
	File *InputFile
	// Video sends the file as a video instead of a photo.
	Video bool
}

// SendPaidMedia sends photos or videos the recipients must pay starsAmount
// Stars to unlock, and returns the message that carries them. payload is an
// arbitrary string the bot receives with the payment.
func (c *MessageMethods) SendPaidMedia(ctx context.Context, chatID int64, starsAmount int64, media []PaidMediaItem, caption string, payload string, opts ...*params.SendMessage) (*types.Message, error) {
	c.Log.Debugf("SendPaidMedia chat_id=%d stars=%d items=%d", chatID, starsAmount, len(media))
	if len(media) == 0 {
		return nil, ErrMediaRequired
	}
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}
	items := make([]tg.InputMediaClass, 0, len(media))
	for _, item := range media {
		if item.File == nil {
			return nil, ErrInputFileEmpty
		}
		kind := mediaKindPhoto
		if item.Video {
			kind = mediaKindVideo
		}
		input, err := resolveFile(ctx, item.File, c.Client, kind)
		if err != nil {
			return nil, fmt.Errorf("send paid media: %w", err)
		}
		switch input.(type) {
		case *tg.InputMediaUploadedPhoto, *tg.InputMediaUploadedDocument:
			if input, err = c.uploadMediaReference(ctx, peer, input); err != nil {
				return nil, fmt.Errorf("send paid media: %w", err)
			}
		}
		items = append(items, input)
	}
	opt := params.GetOptDef(&params.SendMessage{}, opts...)
	paid := &tg.InputMediaPaidMedia{
		StarsAmount:   starsAmount,
		ExtendedMedia: items,
		Payload:       payload,
	}
	return c.sendMediaInternal(ctx, peer, paid, caption, opt)
}

// uploadMediaReference finishes a fresh upload with messages.uploadMedia and
// returns the input media that references the stored photo or document.
func (c *Client) uploadMediaReference(ctx context.Context, peer tg.InputPeerClass, media tg.InputMediaClass) (tg.InputMediaClass, error) {
	result, err := c.Raw().MessagesUploadMedia(ctx, &tg.MessagesUploadMediaRequest{
		Peer:  peer,
		Media: media,
	})
	if err != nil {
		return nil, fmt.Errorf("upload media: %w", err)
	}
	switch uploaded := result.(type) {
	case *tg.MessageMediaPhoto:
		photo, ok := uploaded.Photo.(*tg.Photo)
		if !ok {
			return nil, fmt.Errorf("upload media: unexpected photo type %T", uploaded.Photo)
		}
		return &tg.InputMediaPhoto{ID: &tg.InputPhoto{
			ID:            photo.ID,
			AccessHash:    photo.AccessHash,
			FileReference: photo.FileReference,
		}}, nil
	case *tg.MessageMediaDocument:
		document, ok := uploaded.Document.(*tg.Document)
		if !ok {
			return nil, fmt.Errorf("upload media: unexpected document type %T", uploaded.Document)
		}
		return &tg.InputMediaDocument{ID: &tg.InputDocument{
			ID:            document.ID,
			AccessHash:    document.AccessHash,
			FileReference: document.FileReference,
		}}, nil
	default:
		return nil, fmt.Errorf("upload media: unexpected result type %T", result)
	}
}
