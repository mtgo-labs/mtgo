package types

import (
	"testing"

	"github.com/mtgo-labs/mtgo/tg"
)

func TestParseNewsfeedPosition(t *testing.T) {
	pos := ParseNewsfeedPosition(&tg.FeedPosition{
		Date: 1700000000,
		Peer: &tg.PeerChannel{ChannelID: 100},
		ID:   9,
	})
	if pos == nil {
		t.Fatal("ParseNewsfeedPosition() = nil")
	}
	if pos.Date.Unix() != 1700000000 || pos.ChatID != -1000000000100 || pos.MessageID != 9 {
		t.Errorf("position = %#v, want channel post 9 dated 1700000000", pos)
	}
	if ParseNewsfeedPosition(nil) != nil {
		t.Error("ParseNewsfeedPosition(nil) != nil")
	}
}

func newsfeedSponsoredBatch() *tg.MessagesSponsoredMessages {
	return &tg.MessagesSponsoredMessages{
		PostsBetween:    3,
		FirstAfterPosts: 5,
		Messages: []*tg.SponsoredMessage{
			{
				RandomID:    []byte("ad1"),
				Title:       "Title",
				Message:     "hello",
				URL:         "https://t.me/x",
				ButtonText:  "Open",
				Recommended: true,
				CanReport:   true,
				Entities:    []tg.MessageEntityClass{&tg.MessageEntityBold{Offset: 0, Length: 5}},
				Photo: &tg.Photo{
					ID:            7,
					AccessHash:    8,
					FileReference: []byte("fr"),
					Date:          1,
					DCID:          2,
					Sizes:         []tg.PhotoSizeClass{&tg.PhotoSize{Type: "x", W: 100, H: 50, Size: 1000}},
				},
				Media: &tg.MessageMediaDocument{Document: &tg.Document{
					ID:            9,
					AccessHash:    10,
					FileReference: []byte("fr"),
					Date:          1,
					DCID:          2,
					MimeType:      "video/mp4",
					Size:          5000,
					Attributes:    []tg.DocumentAttributeClass{&tg.DocumentAttributeVideo{W: 640, H: 360, Duration: 15}},
				}},
				Color:              &tg.PeerColor{Color: 4, BackgroundEmojiID: 55},
				SponsorInfo:        "sponsor",
				AdditionalInfo:     "info",
				MinDisplayDuration: 2,
				MaxDisplayDuration: 9,
			},
		},
		Chats: []tg.ChatClass{},
		Users: []tg.UserClass{},
	}
}

func TestParseNewsfeedSponsoredMessages(t *testing.T) {
	batch := newsfeedSponsoredBatch()
	batch.SetFlags()

	got := ParseNewsfeedSponsoredMessages(batch)
	if got == nil || len(got.Messages) != 1 {
		t.Fatalf("batch = %#v, want one sponsored message", got)
	}
	if got.MessagesBeforeFirst != 5 || got.MessagesBetween != 3 {
		t.Errorf("placement = %d/%d, want 5 posts before the first ad and 3 between", got.MessagesBeforeFirst, got.MessagesBetween)
	}
	ad := got.Messages[0]
	if string(ad.ID) != "ad1" || ad.Title != "Title" || ad.Text != "hello" || ad.URL != "https://t.me/x" || ad.ButtonText != "Open" {
		t.Errorf("ad = %#v, want the advertised content", ad)
	}
	if !ad.IsRecommended || !ad.CanBeReported {
		t.Errorf("ad flags = recommended %v reportable %v, want both true", ad.IsRecommended, ad.CanBeReported)
	}
	if len(ad.Entities) != 1 || ad.Entities[0].Type != MessageEntityTypeBold {
		t.Errorf("entities = %#v, want one bold entity", ad.Entities)
	}
	if ad.Photo == nil || ad.Photo.ID != 7 || ad.Photo.Width != 100 || ad.Photo.Height != 50 {
		t.Errorf("photo = %#v, want photo 7 at 100x50", ad.Photo)
	}
	video, ok := ad.Media.(*Document)
	if !ok || video.FileID == "" || video.Width != 640 || video.Height != 360 || video.Duration != 15 {
		t.Errorf("media = %#v, want the attached video", ad.Media)
	}
	if ad.AccentColorID != 4 || ad.BackgroundCustomEmojiID != 55 {
		t.Errorf("colors = %d/%d, want accent 4 with background emoji 55", ad.AccentColorID, ad.BackgroundCustomEmojiID)
	}
	if ad.SponsorInfo != "sponsor" || ad.AdditionalInfo != "info" || ad.MinDisplayDuration != 2 || ad.MaxDisplayDuration != 9 {
		t.Errorf("ad details = %#v, want sponsor info and display bounds", ad)
	}
}

func TestParseNewsfeedSponsoredMessages_SpacingFallback(t *testing.T) {
	// Without the first_after_posts flag the first ad follows the regular spacing.
	batch := newsfeedSponsoredBatch()
	batch.Flags = tg.Fields(0)

	got := ParseNewsfeedSponsoredMessages(batch)
	if got.MessagesBeforeFirst != 3 {
		t.Errorf("posts before the first ad = %d, want the 3 of the regular spacing", got.MessagesBeforeFirst)
	}
}

func TestParseNewsfeedSponsoredMessages_EmptyAndNil(t *testing.T) {
	empty := ParseNewsfeedSponsoredMessages(&tg.MessagesSponsoredMessagesEmpty{})
	if empty == nil || len(empty.Messages) != 0 || empty.MessagesBeforeFirst != 0 || empty.MessagesBetween != 0 {
		t.Errorf("empty batch = %#v, want no messages and zero spacing", empty)
	}
	if ParseNewsfeedSponsoredMessages(nil) != nil {
		t.Error("ParseNewsfeedSponsoredMessages(nil) != nil")
	}
}

func TestParseSponsoredMessage_CollectibleColorAndOtherMedia(t *testing.T) {
	ad := parseNewsfeedSponsoredMessage(&tg.SponsoredMessage{
		Color: &tg.PeerColorCollectible{AccentColor: 7, BackgroundEmojiID: 88},
		Media: &tg.MessageMediaWebPage{},
	}, nil)
	if ad.AccentColorID != 7 || ad.BackgroundCustomEmojiID != 88 {
		t.Errorf("colors = %d/%d, want the collectible accent and background", ad.AccentColorID, ad.BackgroundCustomEmojiID)
	}
	if ad.Media != nil {
		t.Errorf("media = %#v, want nil for a non-photo, non-document attachment", ad.Media)
	}
	if ad.Photo != nil {
		t.Errorf("photo = %#v, want nil when none is attached", ad.Photo)
	}

	ad = parseNewsfeedSponsoredMessage(&tg.SponsoredMessage{
		Photo: &tg.PhotoEmpty{ID: 1},
		Media: &tg.MessageMediaPhoto{Photo: &tg.Photo{ID: 2, AccessHash: 3, FileReference: []byte("fr"), Date: 1, DCID: 2}},
	}, nil)
	if ad.Photo != nil {
		t.Errorf("photo = %#v, want nil for an empty photo", ad.Photo)
	}
	if _, ok := ad.Media.(*PhotoMedia); !ok {
		t.Errorf("media = %#v, want a photo", ad.Media)
	}
}

func TestParseSponsoredMessageReportResult(t *testing.T) {
	choose := ParseSponsoredMessageReportResult(&tg.ChannelsSponsoredMessageReportResultChooseOption{
		Title:   "Why?",
		Options: []*tg.SponsoredMessageReportOption{{Text: "Scam", Option: []byte("opt1")}},
	})
	if choose == nil || choose.Status != SponsoredMessageReportStatusOptionRequired || choose.Title != "Why?" {
		t.Fatalf("result = %#v, want a choice titled Why?", choose)
	}
	if len(choose.Options) != 1 || choose.Options[0].Text != "Scam" || string(choose.Options[0].ID) != "opt1" {
		t.Errorf("options = %#v, want the scam option", choose.Options)
	}

	hidden := ParseSponsoredMessageReportResult(&tg.ChannelsSponsoredMessageReportResultAdsHidden{})
	if hidden == nil || hidden.Status != SponsoredMessageReportStatusAdsHidden || hidden.Options != nil {
		t.Errorf("ads-hidden result = %#v", hidden)
	}

	reported := ParseSponsoredMessageReportResult(&tg.ChannelsSponsoredMessageReportResultReported{})
	if reported == nil || reported.Status != SponsoredMessageReportStatusReported {
		t.Errorf("reported result = %#v", reported)
	}
	if ParseSponsoredMessageReportResult(nil) != nil {
		t.Error("ParseSponsoredMessageReportResult(nil) != nil")
	}
}

func TestParseNewsfeedRecommendations_EmptySlots(t *testing.T) {
	raw := &tg.FeedForYouFeed{
		Items: []tg.FeedItemClass{
			&tg.FeedItemMessage{Message: &tg.MessageEmpty{ID: 1}},
			&tg.FeedItemMessageGroup{Messages: []tg.MessageClass{
				&tg.Message{ID: 2, Date: 1, PeerID: &tg.PeerChannel{ChannelID: 100}},
				&tg.MessageEmpty{ID: 3},
			}},
			&tg.FeedItemMessage{Message: &tg.Message{ID: 4, Date: 1, PeerID: &tg.PeerChannel{ChannelID: 100}}},
		},
		Chats: []tg.ChatClass{},
		Users: []tg.UserClass{},
	}

	got := ParseNewsfeedRecommendations(raw, nil)
	if got == nil || len(got.Items) != 2 {
		t.Fatalf("recommendations = %#v, want two items", got)
	}
	// Ranks count the raw posts, so the empty slot still advances the album.
	if item := got.Items[0]; item.Kind != NewsfeedItemKindAlbum || item.RecommendationRank != 1 || len(item.Messages) != 1 || item.Messages[0].ID != 2 {
		t.Errorf("item 0 = %#v, want a one-post album at rank 1", item)
	}
	if item := got.Items[1]; item.Kind != NewsfeedItemKindMessage || item.RecommendationRank != 3 || item.Message == nil || item.Message.ID != 4 {
		t.Errorf("item 1 = %#v, want post 4 at rank 3", item)
	}
	if ParseNewsfeedRecommendations(nil, nil) != nil {
		t.Error("ParseNewsfeedRecommendations(nil) != nil")
	}
}

func TestParseNewsfeedInterestCategories(t *testing.T) {
	got := ParseNewsfeedInterestCategories(&tg.FeedInterestCategories{
		Categories: []*tg.FeedInterestCategory{nil, {ID: 1, Title: "Tech", Emoji: "wrench"}, {ID: 2, Title: "Art", EmojiDocumentID: 9}},
		Selected:   []int32{2},
	})
	if got == nil || len(got.Categories) != 2 {
		t.Fatalf("categories = %#v, want two", got)
	}
	if got.Categories[0].ID != 1 || got.Categories[0].Emoji != "wrench" || got.Categories[0].CustomEmojiID != 0 {
		t.Errorf("category 0 = %#v", got.Categories[0])
	}
	if got.Categories[1].CustomEmojiID != 9 || got.Categories[1].Emoji != "" {
		t.Errorf("category 1 = %#v, want custom emoji 9", got.Categories[1])
	}
	if len(got.SelectedCategoryIDs) != 1 || got.SelectedCategoryIDs[0] != 2 {
		t.Errorf("selected = %v, want [2]", got.SelectedCategoryIDs)
	}
	if ParseNewsfeedInterestCategories(nil) != nil {
		t.Error("ParseNewsfeedInterestCategories(nil) != nil")
	}
}
