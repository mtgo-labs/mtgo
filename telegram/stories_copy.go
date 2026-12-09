package telegram

import (
	"context"
	"fmt"

	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// CopyStoryOption configures [StoryMethods.CopyStory].
type CopyStoryOption struct {
	// Caption replaces the caption of the source story: nil keeps the
	// original caption and an empty string removes it. ParseMode and
	// Entities format the new caption; Entities, when set, are sent as is.
	Caption   *string
	ParseMode params.ParseMode
	Entities  []tg.MessageEntityClass
	// Period is the story expiration period in seconds (Premium users only).
	// nil uses the default period.
	Period *int32
	// PrivacyRules restricts who can view the copy. Empty uses the default
	// privacy settings.
	PrivacyRules []tg.InputPrivacyRuleClass
	// NoForwards protects the copy from forwarding and saving.
	NoForwards bool
}

// CopyStory posts the story storyID of sourceChatID again as a new story of
// targetChatID, optionally with a new caption, privacy, and lifetime.
//
// The server copies the media of the source story; nothing is downloaded or
// uploaded.
//
// Returns an error if:
//   - either peer cannot be resolved
//   - a new caption cannot be parsed
//   - the RPC call fails
//
// Example:
//
//	story, err := client.CopyStory(ctx, myChatID, sourceChatID, 123)
//	if err != nil {
//		log.Fatal(err)
//	}
//	fmt.Println("Copied as story", story.ID)
func (c *StoryMethods) CopyStory(ctx context.Context, targetChatID, sourceChatID int64, storyID int32, opts ...*CopyStoryOption) (*types.Story, error) {
	c.Log.Debugf("CopyStory to=%d from=%d story=%d", targetChatID, sourceChatID, storyID)
	targetPeer, err := resolvePeer(ctx, c.Client, targetChatID)
	if err != nil {
		return nil, fmt.Errorf("resolve target peer: %w", err)
	}
	sourcePeer, err := resolvePeer(ctx, c.Client, sourceChatID)
	if err != nil {
		return nil, fmt.Errorf("resolve source peer: %w", err)
	}
	opt := getOptDef(&CopyStoryOption{}, opts...)

	req := &tg.StoriesSendStoryRequest{
		Noforwards:   opt.NoForwards,
		Peer:         targetPeer,
		Media:        &tg.InputMediaStory{Peer: sourcePeer, ID: storyID},
		PrivacyRules: opt.PrivacyRules,
		RandomID:     c.RandomID(),
	}
	if opt.Period != nil {
		req.Period = *opt.Period
	}
	if opt.Caption != nil {
		text, entities, err := c.parseText(*opt.Caption, opt.ParseMode)
		if err != nil {
			return nil, fmt.Errorf("parse caption: %w", err)
		}
		if len(opt.Entities) > 0 {
			entities = opt.Entities
		}
		req.Caption = text
		req.Entities = entities
	}
	req.SetFlags()
	if opt.Caption != nil {
		// An empty caption is a request to remove the caption, so its flag
		// is set even though the value is zero.
		req.Flags.Set(0)
	}

	result, err := c.Raw().StoriesSendStory(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("copy story: %w", err)
	}
	return extractStoryFromUpdates(result)
}
