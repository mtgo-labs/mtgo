package types

import (
	"time"

	"github.com/mtgo-labs/mtgo/internal/peerid"
	"github.com/mtgo-labs/mtgo/tg"
)

// NewsfeedPosition locates a channel post in the newsfeed by its date, channel,
// and message ID. Build one from a feed message to resume a listing at that
// post, or pass it to ReadNewsfeed to mark the feed as read up to it.
//
// Example:
//
//	pos := types.NewsfeedPosition{Date: msg.Date, ChatID: msg.ChatID, MessageID: msg.ID}
//	older, err := client.GetNewsfeed(ctx, &telegram.NewsfeedOption{FromPosition: &pos})
type NewsfeedPosition struct {
	// Date is the date of the post.
	Date time.Time
	// ChatID is the marked ID of the channel the post belongs to.
	ChatID int64
	// MessageID is the ID of the post within the channel.
	MessageID int32
}

// ParseNewsfeedPosition converts an MTProto FeedPosition into a
// NewsfeedPosition. Returns nil if raw is nil.
func ParseNewsfeedPosition(raw *tg.FeedPosition) *NewsfeedPosition {
	if raw == nil {
		return nil
	}
	return &NewsfeedPosition{
		Date:      time.Unix(int64(raw.Date), 0),
		ChatID:    peerid.MarkFromPeer(raw.Peer),
		MessageID: raw.ID,
	}
}

// NewsfeedItemKind identifies which field of NewsfeedItem is populated.
type NewsfeedItemKind string

const (
	// NewsfeedItemKindMessage is a single recommended post.
	NewsfeedItemKindMessage NewsfeedItemKind = "message"
	// NewsfeedItemKindAlbum is a group of posts returned as one recommendation.
	NewsfeedItemKindAlbum NewsfeedItemKind = "album"
	// NewsfeedItemKindInterestCategories is a prompt to select interest
	// categories.
	NewsfeedItemKindInterestCategories NewsfeedItemKind = "interest_categories"
)

// NewsfeedItem is one entry of the newsfeed recommendations, in display order.
type NewsfeedItem struct {
	// Kind selects which field is populated.
	Kind NewsfeedItemKind
	// RecommendationRank is the one-based position of the post, or of the
	// first post of an album, among the recommended messages. It is 0 for an
	// interest-categories prompt.
	RecommendationRank int
	// Message is the recommended post; set when Kind is NewsfeedItemKindMessage.
	Message *Message
	// Messages are the posts of the album; set when Kind is
	// NewsfeedItemKindAlbum.
	Messages []*Message
}

// NewsfeedRecommendations are the recommended channel posts of the newsfeed.
type NewsfeedRecommendations struct {
	// Items are the recommended posts, albums, and interest-categories
	// prompts, in display order.
	Items []*NewsfeedItem
	// RecommendationID identifies this recommendation result; 0 when the
	// server did not assign one.
	RecommendationID int64
}

// ParseNewsfeedRecommendations converts an MTProto ForYouFeed into
// NewsfeedRecommendations, parsing the recommended posts with binder.
// Returns nil if raw is nil.
func ParseNewsfeedRecommendations(raw *tg.FeedForYouFeed, binder MessageBinder) *NewsfeedRecommendations {
	if raw == nil {
		return nil
	}
	pm := NewPeerMapFromClasses(raw.Users, raw.Chats)
	result := &NewsfeedRecommendations{
		Items:            make([]*NewsfeedItem, 0, len(raw.Items)),
		RecommendationID: raw.RecommendationID,
	}
	rank := 1
	for _, entry := range raw.Items {
		switch item := entry.(type) {
		case *tg.FeedItemMessage:
			message := parseFeedMessage(item.Message, pm, binder)
			if message == nil {
				continue
			}
			result.Items = append(result.Items, &NewsfeedItem{
				Kind:               NewsfeedItemKindMessage,
				RecommendationRank: rank,
				Message:            message,
			})
			rank++
		case *tg.FeedItemMessageGroup:
			messages := make([]*Message, 0, len(item.Messages))
			for _, post := range item.Messages {
				if message := parseFeedMessage(post, pm, binder); message != nil {
					messages = append(messages, message)
				}
			}
			result.Items = append(result.Items, &NewsfeedItem{
				Kind:               NewsfeedItemKindAlbum,
				RecommendationRank: rank,
				Messages:           messages,
			})
			rank += len(item.Messages)
		case *tg.FeedItemInterestCategories:
			result.Items = append(result.Items, &NewsfeedItem{Kind: NewsfeedItemKindInterestCategories})
		}
	}
	return result
}

// parseFeedMessage parses one feed post; nil for an empty slot.
func parseFeedMessage(raw tg.MessageClass, pm *PeerMap, binder MessageBinder) *Message {
	if _, empty := raw.(*tg.MessageEmpty); empty {
		return nil
	}
	message := ParseMessage(raw, pm)
	if message != nil {
		message.SetBinder(binder)
	}
	return message
}

// NewsfeedInterestCategory is an interest category used to recommend posts in
// the newsfeed.
type NewsfeedInterestCategory struct {
	// ID is the category identifier.
	ID int32
	// Title is the category title.
	Title string
	// Emoji is the emoji of the category; empty when none.
	Emoji string
	// CustomEmojiID is the custom emoji document of the category; 0 when none.
	CustomEmojiID int64
}

// NewsfeedInterestCategories are the available interest categories and the
// current user's selection.
type NewsfeedInterestCategories struct {
	// Categories are the available categories.
	Categories []NewsfeedInterestCategory
	// SelectedCategoryIDs are the identifiers of the selected categories.
	SelectedCategoryIDs []int32
}

// ParseNewsfeedInterestCategories converts an MTProto InterestCategories into
// NewsfeedInterestCategories. A not-modified result yields empty lists.
// Returns nil if raw is nil.
func ParseNewsfeedInterestCategories(raw tg.InterestCategoriesClass) *NewsfeedInterestCategories {
	if raw == nil {
		return nil
	}
	full, ok := raw.(*tg.FeedInterestCategories)
	if !ok {
		return &NewsfeedInterestCategories{}
	}
	result := &NewsfeedInterestCategories{
		Categories:          make([]NewsfeedInterestCategory, 0, len(full.Categories)),
		SelectedCategoryIDs: full.Selected,
	}
	for _, category := range full.Categories {
		if category == nil {
			continue
		}
		result.Categories = append(result.Categories, NewsfeedInterestCategory{
			ID:            category.ID,
			Title:         category.Title,
			Emoji:         category.Emoji,
			CustomEmojiID: category.EmojiDocumentID,
		})
	}
	return result
}

// NewsfeedSponsoredMessage is a sponsored message of the newsfeed and its
// placement rules.
type NewsfeedSponsoredMessage struct {
	// ID is the unique identifier of the sponsored message, used to view,
	// click, and report it.
	ID []byte
	// Title is the title of the advertised chat.
	Title string
	// Text is the body of the sponsored message.
	Text string
	// URL is the URL the sponsored message opens.
	URL string
	// ButtonText is the label of the sponsored message's button.
	ButtonText string
	// IsRecommended reports that the sponsored message is a recommended
	// channel.
	IsRecommended bool
	// CanBeReported reports that the sponsored message can be reported.
	CanBeReported bool
	// Entities are the formatting entities of Text.
	Entities []*MessageEntity
	// Photo is the photo of the advertised chat; nil when none.
	Photo *Photo
	// Media is the attached photo, animation, or video; nil when none.
	Media Media
	// AccentColorID is the accent color of the sponsored message; 0 when the
	// default color applies.
	AccentColorID int32
	// BackgroundCustomEmojiID is the custom emoji of the background pattern;
	// 0 when none.
	BackgroundCustomEmojiID int64
	// SponsorInfo is the sponsor information text; empty when none.
	SponsorInfo string
	// AdditionalInfo is the additional information text; empty when none.
	AdditionalInfo string
	// MinDisplayDuration and MaxDisplayDuration bound how long the sponsored
	// message is displayed in seconds; 0 when unbounded.
	MinDisplayDuration int32
	MaxDisplayDuration int32
}

// NewsfeedSponsoredMessages are the sponsored messages of the newsfeed and
// where to display them.
//
// Fetch more after displaying the whole batch. When Messages is empty, wait
// until the user reopens the newsfeed before fetching again. If the user
// reaches the end of the feed before seeing any sponsored message, display the
// first one after the final post.
type NewsfeedSponsoredMessages struct {
	// Messages are the sponsored messages to display.
	Messages []*NewsfeedSponsoredMessage
	// MessagesBeforeFirst is the number of posts to show before the first ad.
	MessagesBeforeFirst int32
	// MessagesBetween is the number of posts to show between ads.
	MessagesBetween int32
}

// ParseNewsfeedSponsoredMessages converts an MTProto SponsoredMessages into
// NewsfeedSponsoredMessages. Returns nil if raw is nil.
func ParseNewsfeedSponsoredMessages(raw tg.SponsoredMessagesClass) *NewsfeedSponsoredMessages {
	if raw == nil {
		return nil
	}
	full, ok := raw.(*tg.MessagesSponsoredMessages)
	if !ok {
		return &NewsfeedSponsoredMessages{}
	}
	result := &NewsfeedSponsoredMessages{
		Messages:            make([]*NewsfeedSponsoredMessage, 0, len(full.Messages)),
		MessagesBeforeFirst: full.PostsBetween,
		MessagesBetween:     full.PostsBetween,
	}
	// first_after_posts is an optional field; the flag, not the value, says
	// whether the server sent it.
	if full.Flags.Has(3) {
		result.MessagesBeforeFirst = full.FirstAfterPosts
	}
	var users map[int64]*tg.User
	for _, u := range full.Users {
		if user, ok := u.(*tg.User); ok {
			if users == nil {
				users = make(map[int64]*tg.User, len(full.Users))
			}
			users[user.ID] = user
		}
	}
	for _, message := range full.Messages {
		result.Messages = append(result.Messages, parseNewsfeedSponsoredMessage(message, users))
	}
	return result
}

// parseNewsfeedSponsoredMessage converts one sponsored message.
func parseNewsfeedSponsoredMessage(raw *tg.SponsoredMessage, users map[int64]*tg.User) *NewsfeedSponsoredMessage {
	message := &NewsfeedSponsoredMessage{
		ID:                 raw.RandomID,
		Title:              raw.Title,
		Text:               raw.Message,
		URL:                raw.URL,
		ButtonText:         raw.ButtonText,
		IsRecommended:      raw.Recommended,
		CanBeReported:      raw.CanReport,
		Entities:           ParseMessageEntitiesWithUsers(raw.Entities, users),
		Photo:              ParsePhoto(raw.Photo),
		Media:              parseSponsoredMedia(raw.Media),
		SponsorInfo:        raw.SponsorInfo,
		AdditionalInfo:     raw.AdditionalInfo,
		MinDisplayDuration: raw.MinDisplayDuration,
		MaxDisplayDuration: raw.MaxDisplayDuration,
	}
	switch color := raw.Color.(type) {
	case *tg.PeerColor:
		message.AccentColorID = color.Color
		message.BackgroundCustomEmojiID = color.BackgroundEmojiID
	case *tg.PeerColorCollectible:
		message.AccentColorID = color.AccentColor
		message.BackgroundCustomEmojiID = color.BackgroundEmojiID
	}
	return message
}

// parseSponsoredMedia keeps the photo, animation, or video attached to a
// sponsored message; other media kinds yield nil.
func parseSponsoredMedia(raw tg.MessageMediaClass) Media {
	switch raw.(type) {
	case *tg.MessageMediaPhoto, *tg.MessageMediaDocument:
		return ParseMedia(raw)
	}
	return nil
}

// SponsoredMessageReportOption is an option offered when reporting a
// sponsored message.
type SponsoredMessageReportOption struct {
	// Text is the text of the option.
	Text string
	// ID is the identifier to pass back as the report option.
	ID []byte
}

// SponsoredMessageReportStatus is the outcome of reporting a sponsored
// message.
type SponsoredMessageReportStatus string

const (
	// SponsoredMessageReportStatusReported means the report was accepted.
	SponsoredMessageReportStatusReported SponsoredMessageReportStatus = "reported"
	// SponsoredMessageReportStatusAdsHidden means the report was accepted and
	// ads were hidden for the logged-in user.
	SponsoredMessageReportStatusAdsHidden SponsoredMessageReportStatus = "ads_hidden"
	// SponsoredMessageReportStatusOptionRequired means the user must choose
	// one of the offered options and report again.
	SponsoredMessageReportStatusOptionRequired SponsoredMessageReportStatus = "option_required"
)

// SponsoredMessageReportResult is the result of reporting a sponsored message.
// When Status is SponsoredMessageReportStatusOptionRequired, Title and Options
// describe the choice to present.
type SponsoredMessageReportResult struct {
	// Status is the status of the report.
	Status SponsoredMessageReportStatus
	// Title is the title of the options to display.
	Title string
	// Options are the options to choose from when more input is required.
	Options []SponsoredMessageReportOption
}

// ParseSponsoredMessageReportResult converts an MTProto
// SponsoredMessageReportResult into a SponsoredMessageReportResult.
// Returns nil if raw is nil.
func ParseSponsoredMessageReportResult(raw tg.SponsoredMessageReportResultClass) *SponsoredMessageReportResult {
	if raw == nil {
		return nil
	}
	switch result := raw.(type) {
	case *tg.ChannelsSponsoredMessageReportResultChooseOption:
		parsed := &SponsoredMessageReportResult{
			Status: SponsoredMessageReportStatusOptionRequired,
			Title:  result.Title,
		}
		for _, option := range result.Options {
			parsed.Options = append(parsed.Options, SponsoredMessageReportOption{
				Text: option.Text,
				ID:   option.Option,
			})
		}
		return parsed
	case *tg.ChannelsSponsoredMessageReportResultAdsHidden:
		return &SponsoredMessageReportResult{Status: SponsoredMessageReportStatusAdsHidden}
	default:
		return &SponsoredMessageReportResult{Status: SponsoredMessageReportStatusReported}
	}
}
