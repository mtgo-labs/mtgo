package telegram

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mtgo-labs/mtgo/internal/peerid"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// queuedInvoker answers RPCs from a FIFO queue, so a multi-page listing can
// be driven call by call.
type queuedInvoker struct {
	*mockMessagesInvoker
	queue []tg.TLObject
}

func (q *queuedInvoker) RPCInvoke(_ context.Context, input tg.TLObject, _ func(*tg.Reader) (tg.TLObject, error)) (tg.TLObject, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.calls = append(q.calls, input)
	// A queued-by-constructor result answers the call first, so fixtures that
	// resolve peers or connections keep working alongside paged listings.
	if result, ok := q.results[input.ConstructorID()]; ok {
		return result, nil
	}
	if len(q.queue) == 0 {
		q.t.Fatalf("unexpected RPC %T: no result queued", input)
		return nil, nil
	}
	result := q.queue[0]
	q.queue = q.queue[1:]
	return result, nil
}

func newClientWithQueue(t testing.TB, results ...tg.TLObject) (*Client, *queuedInvoker) {
	t.Helper()
	c, inv := newClientWithMock(t)
	queued := &queuedInvoker{mockMessagesInvoker: inv, queue: results}
	c.testInvoker = queued
	return c, queued
}

// assertFeedPosition checks that a wire position locates the given post.
func assertFeedPosition(t testing.TB, got *tg.FeedPosition, date int32, channel int64, id int32) {
	t.Helper()
	if got == nil {
		t.Fatalf("position = nil, want channel %d post %d", channel, id)
	}
	channelPeer, ok := got.Peer.(*tg.PeerChannel)
	if !ok {
		t.Fatalf("position = %#v, want channel %d post %d", got, channel, id)
	}
	if got.Date != date || channelPeer.ChannelID != channel || got.ID != id {
		t.Errorf("position = %#v, want channel %d post %d dated %d", got, channel, id, date)
	}
}

func feedPost(id, date int32, channel int64, text string) *tg.Message {
	return &tg.Message{ID: id, Date: date, PeerID: &tg.PeerChannel{ChannelID: channel}, Message: text}
}

func feedPage(posts ...tg.MessageClass) *tg.FeedFeedMessages {
	return &tg.FeedFeedMessages{Messages: posts, Chats: []tg.ChatClass{}, Users: []tg.UserClass{}}
}

func feedMessageIDs(posts []*types.Message) []int32 {
	ids := make([]int32, 0, len(posts))
	for _, post := range posts {
		ids = append(ids, post.ID)
	}
	return ids
}

func TestGetNewsfeed_Paginates(t *testing.T) {
	c, inv := newClientWithQueue(t,
		feedPage(feedPost(10, 100, 100, "first"), feedPost(9, 99, 100, "second")),
		feedPage(feedPost(9, 99, 100, "second"), feedPost(8, 98, 100, "third")),
	)

	posts, err := c.GetNewsfeed(context.Background(), &NewsfeedOption{Limit: 3})
	if err != nil {
		t.Fatalf("GetNewsfeed() error: %v", err)
	}
	if got := feedMessageIDs(posts); len(got) != 3 || got[0] != 10 || got[1] != 9 || got[2] != 8 {
		t.Fatalf("post IDs = %v, want [10 9 8]", got)
	}
	if posts[0].Text != "first" || posts[0].ChatID != peerid.MarkChannel(100) {
		t.Errorf("first post = ID %d chat %d %q, want parsed channel post", posts[0].ID, posts[0].ChatID, posts[0].Text)
	}
	if inv.callCount() != 2 {
		t.Fatalf("RPC calls = %d, want 2", inv.callCount())
	}

	first, ok := inv.callAt(t, 0).(*tg.FeedGetFeedRequest)
	if !ok {
		t.Fatalf("call 0 = %T, want FeedGetFeedRequest", inv.callAt(t, 0))
	}
	if first.OffsetPosition != nil || first.AddOffset != 0 || first.Limit != 3 || first.OffsetToMaxRead {
		t.Errorf("first request = %#v, want newest three posts", first)
	}
	second, ok := inv.callAt(t, 1).(*tg.FeedGetFeedRequest)
	if !ok {
		t.Fatalf("call 1 = %T, want FeedGetFeedRequest", inv.callAt(t, 1))
	}
	assertFeedPosition(t, second.OffsetPosition, 99, 100, 9)
	// One extra slot absorbs the post repeated at the page boundary.
	if second.AddOffset != 0 || second.Limit != 2 {
		t.Errorf("second request offset/limit = %d/%d, want 0/2", second.AddOffset, second.Limit)
	}
}

func TestGetNewsfeed_StopsOnRepeatedBoundary(t *testing.T) {
	c, inv := newClientWithQueue(t,
		feedPage(feedPost(10, 100, 100, "first"), feedPost(9, 99, 100, "second")),
		feedPage(feedPost(9, 99, 100, "second")),
	)

	posts, err := c.GetNewsfeed(context.Background(), &NewsfeedOption{Limit: 50})
	if err != nil {
		t.Fatalf("GetNewsfeed() error: %v", err)
	}
	if got := feedMessageIDs(posts); len(got) != 2 || got[0] != 10 || got[1] != 9 {
		t.Fatalf("post IDs = %v, want [10 9]", got)
	}
	if inv.callCount() != 2 {
		t.Errorf("RPC calls = %d, want 2", inv.callCount())
	}
}

func TestGetNewsfeed_NotModified(t *testing.T) {
	c, inv := newClientWithQueue(t, &tg.FeedFeedMessagesNotModified{})

	posts, err := c.GetNewsfeed(context.Background())
	if err != nil {
		t.Fatalf("GetNewsfeed() error: %v", err)
	}
	if posts == nil || len(posts) != 0 {
		t.Errorf("posts = %v, want an empty feed for a not-modified feed", posts)
	}
	req, ok := inv.lastCall().(*tg.FeedGetFeedRequest)
	if !ok {
		t.Fatalf("expected FeedGetFeedRequest, got %T", inv.lastCall())
	}
	if req.Limit != 100 {
		t.Errorf("default limit = %d, want one page of 100", req.Limit)
	}
}

func TestGetNewsfeed_FromPosition(t *testing.T) {
	c, inv := newClientWithQueue(t, &tg.FeedFeedMessagesNotModified{})
	c.CachePeer(100, &tg.InputPeerChannel{ChannelID: 100, AccessHash: 20})
	from := types.NewsfeedPosition{
		Date:      time.Unix(1700000000, 0).UTC(),
		ChatID:    peerid.MarkChannel(100),
		MessageID: 50,
	}

	if _, err := c.GetNewsfeed(context.Background(), &NewsfeedOption{
		FromPosition:     &from,
		ChatFolderID:     3,
		Offset:           -50,
		Limit:            20,
		SourceSettings:   &tg.FeedSourcesSettings{ExcludeArchive: true},
		FromReadPosition: true,
	}); err != nil {
		t.Fatalf("GetNewsfeed() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.FeedGetFeedRequest)
	if !ok {
		t.Fatalf("expected FeedGetFeedRequest, got %T", inv.lastCall())
	}
	// The read position wins over the explicit start on the first page.
	if req.OffsetPosition != nil || !req.OffsetToMaxRead {
		t.Errorf("request = %#v, want start at the read position", req)
	}
	if req.FilterID != 3 || req.AddOffset != -50 {
		t.Errorf("request folder/offset = %d/%d, want 3/-50", req.FilterID, req.AddOffset)
	}
	// A negative offset widens the first page so the newer posts fit in.
	if req.Limit != 50 {
		t.Errorf("request limit = %d, want 50 to hold the 50 newer posts", req.Limit)
	}
	if req.Settings == nil || !req.Settings.ExcludeArchive {
		t.Errorf("request settings = %#v, want archived chats excluded", req.Settings)
	}
}

func TestGetNewsfeed_ExplicitPosition(t *testing.T) {
	c, inv := newClientWithQueue(t, &tg.FeedFeedMessagesNotModified{})
	c.CachePeer(100, &tg.InputPeerChannel{ChannelID: 100, AccessHash: 20})
	from := types.NewsfeedPosition{Date: time.Unix(1700000000, 0), ChatID: peerid.MarkChannel(100), MessageID: 50}

	if _, err := c.GetNewsfeed(context.Background(), &NewsfeedOption{FromPosition: &from, Limit: 20}); err != nil {
		t.Fatalf("GetNewsfeed() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.FeedGetFeedRequest)
	if !ok {
		t.Fatalf("expected FeedGetFeedRequest, got %T", inv.lastCall())
	}
	assertFeedPosition(t, req.OffsetPosition, 1700000000, 100, 50)
	if req.Limit != 20 {
		t.Errorf("limit = %d, want 20", req.Limit)
	}
}

func TestGetNewsfeed_PositionNotChannel(t *testing.T) {
	c, _ := newClientWithQueue(t)
	c.CachePeer(7, &tg.InputPeerUser{UserID: 7, AccessHash: 20})
	from := types.NewsfeedPosition{ChatID: 7, MessageID: 1}

	_, err := c.GetNewsfeed(context.Background(), &NewsfeedOption{FromPosition: &from})
	if !errors.Is(err, ErrNewsfeedNotChannel) {
		t.Fatalf("GetNewsfeed() error = %v, want ErrNewsfeedNotChannel", err)
	}
}

func TestReadNewsfeed(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(100, &tg.InputPeerChannel{ChannelID: 100, AccessHash: 20})
	inv.setResult(tg.FeedReadFeedTypeID, &tg.Updates{})

	position := types.NewsfeedPosition{Date: time.Unix(1700000000, 0), ChatID: peerid.MarkChannel(100), MessageID: 50}
	if err := c.ReadNewsfeed(context.Background(), position, 2); err != nil {
		t.Fatalf("ReadNewsfeed() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.FeedReadFeedRequest)
	if !ok {
		t.Fatalf("expected FeedReadFeedRequest, got %T", inv.lastCall())
	}
	if req.FilterID != 2 {
		t.Errorf("request folder = %d, want 2", req.FilterID)
	}
	assertFeedPosition(t, req.MaxPosition, 1700000000, 100, 50)
}

func TestReadNewsfeed_PositionNotChannel(t *testing.T) {
	c, _ := newClientWithMock(t)
	c.CachePeer(7, &tg.InputPeerUser{UserID: 7, AccessHash: 20})

	err := c.ReadNewsfeed(context.Background(), types.NewsfeedPosition{ChatID: 7}, 0)
	if !errors.Is(err, ErrNewsfeedNotChannel) {
		t.Fatalf("ReadNewsfeed() error = %v, want ErrNewsfeedNotChannel", err)
	}
}

func TestGetRecommendedNewsfeed(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResult(tg.FeedGetForYouTypeID, &tg.FeedForYouFeed{
		Items: []tg.FeedItemClass{
			&tg.FeedItemMessage{Message: feedPost(1, 100, 100, "single")},
			&tg.FeedItemMessageGroup{Messages: []tg.MessageClass{
				feedPost(2, 99, 100, "album 1"),
				feedPost(3, 98, 100, "album 2"),
			}},
			&tg.FeedItemInterestCategories{},
		},
		Chats:            []tg.ChatClass{&tg.Channel{ID: 100, AccessHash: 5, Title: "channel"}},
		Users:            []tg.UserClass{},
		RecommendationID: 777,
	})

	got, err := c.GetRecommendedNewsfeed(context.Background(), 0, true)
	if err != nil {
		t.Fatalf("GetRecommendedNewsfeed() error: %v", err)
	}
	if got.RecommendationID != 777 || len(got.Items) != 3 {
		t.Fatalf("recommendations = %#v, want 3 items with id 777", got)
	}
	if item := got.Items[0]; item.Kind != types.NewsfeedItemKindMessage || item.RecommendationRank != 1 || item.Message == nil || item.Message.ID != 1 {
		t.Errorf("item 0 = %#v, want single post at rank 1", item)
	}
	if item := got.Items[1]; item.Kind != types.NewsfeedItemKindAlbum || item.RecommendationRank != 2 || len(item.Messages) != 2 {
		t.Errorf("item 1 = %#v, want two-post album at rank 2", item)
	}
	if item := got.Items[2]; item.Kind != types.NewsfeedItemKindInterestCategories || item.RecommendationRank != 0 {
		t.Errorf("item 2 = %#v, want interest prompt without a rank", item)
	}
	req, ok := inv.lastCall().(*tg.FeedGetForYouRequest)
	if !ok {
		t.Fatalf("expected FeedGetForYouRequest, got %T", inv.lastCall())
	}
	if !req.Refresh || req.Query != "" || req.Limit != 100 {
		t.Errorf("request = %#v, want refresh with the default limit", req)
	}
}

func TestSearchRecommendedNewsfeed(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResult(tg.FeedGetForYouTypeID, &tg.FeedForYouFeed{})

	if _, err := c.SearchRecommendedNewsfeed(context.Background(), "cats", 5000); err != nil {
		t.Fatalf("SearchRecommendedNewsfeed() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.FeedGetForYouRequest)
	if !ok {
		t.Fatalf("expected FeedGetForYouRequest, got %T", inv.lastCall())
	}
	if req.Query != "cats" || req.Refresh || req.Limit != 5000 {
		t.Errorf("request = %#v, want query cats without refresh and the limit passed through", req)
	}
}

func TestSetNewsfeedMessageInterest(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(100, &tg.InputPeerChannel{ChannelID: 100, AccessHash: 20})
	inv.setResult(tg.FeedLikePostTypeID, &tg.BoolTrue{})
	inv.setResult(tg.FeedDislikePostTypeID, &tg.BoolTrue{})

	if err := c.SetNewsfeedMessageInterest(context.Background(), 100, 55, true); err != nil {
		t.Fatalf("SetNewsfeedMessageInterest(like) error: %v", err)
	}
	if req, ok := inv.lastCall().(*tg.FeedLikePostRequest); !ok || req.MsgID != 55 || req.Peer == nil {
		t.Errorf("like request = %#v (%T), want post 55", req, inv.lastCall())
	}
	if err := c.SetNewsfeedMessageInterest(context.Background(), 100, 56, false); err != nil {
		t.Fatalf("SetNewsfeedMessageInterest(dislike) error: %v", err)
	}
	if req, ok := inv.lastCall().(*tg.FeedDislikePostRequest); !ok || req.MsgID != 56 || req.Peer == nil {
		t.Errorf("dislike request = %#v (%T), want post 56", req, inv.lastCall())
	}
}

func TestGetNewsfeedSponsoredMessages_Empty(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResult(tg.FeedGetSponsoredMessagesTypeID, &tg.MessagesSponsoredMessagesEmpty{})

	got, err := c.GetNewsfeedSponsoredMessages(context.Background(), true)
	if err != nil {
		t.Fatalf("GetNewsfeedSponsoredMessages() error: %v", err)
	}
	if got == nil || len(got.Messages) != 0 || got.MessagesBeforeFirst != 0 || got.MessagesBetween != 0 {
		t.Fatalf("sponsored messages = %#v, want an empty batch", got)
	}
	req, ok := inv.lastCall().(*tg.FeedGetSponsoredMessagesRequest)
	if !ok || !req.ForYou {
		t.Errorf("request = %#v (%T), want the recommendations feed", req, inv.lastCall())
	}
}

func TestNewsfeedSponsoredMessageActions(t *testing.T) {
	c, inv := newClientWithMock(t)
	id := []byte("ad-1")
	inv.setResult(tg.MessagesViewSponsoredMessageTypeID, &tg.BoolTrue{})
	inv.setResult(tg.MessagesClickSponsoredMessageTypeID, &tg.BoolTrue{})
	inv.setResult(tg.MessagesReportSponsoredMessageTypeID, &tg.ChannelsSponsoredMessageReportResultAdsHidden{})

	if err := c.ViewNewsfeedSponsoredMessage(context.Background(), id); err != nil {
		t.Fatalf("ViewNewsfeedSponsoredMessage() error: %v", err)
	}
	if req, ok := inv.lastCall().(*tg.MessagesViewSponsoredMessageRequest); !ok || string(req.RandomID) != "ad-1" {
		t.Errorf("view request = %#v (%T), want sponsored message ad-1", req, inv.lastCall())
	}

	if err := c.ClickNewsfeedSponsoredMessage(context.Background(), id, true, false); err != nil {
		t.Fatalf("ClickNewsfeedSponsoredMessage() error: %v", err)
	}
	if req, ok := inv.lastCall().(*tg.MessagesClickSponsoredMessageRequest); !ok || !req.Media || req.Fullscreen || string(req.RandomID) != "ad-1" {
		t.Errorf("click request = %#v (%T), want media click on ad-1", req, inv.lastCall())
	}

	result, err := c.ReportNewsfeedSponsoredMessage(context.Background(), id, nil)
	if err != nil {
		t.Fatalf("ReportNewsfeedSponsoredMessage() error: %v", err)
	}
	if result == nil || result.Status != types.SponsoredMessageReportStatusAdsHidden {
		t.Errorf("report result = %#v, want ads hidden", result)
	}
	if req, ok := inv.lastCall().(*tg.MessagesReportSponsoredMessageRequest); !ok || string(req.RandomID) != "ad-1" || req.Option != nil {
		t.Errorf("report request = %#v (%T), want ad-1 without an option", req, inv.lastCall())
	}
}

func TestNewsfeedInterestCategories(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResult(tg.FeedGetInterestCategoriesTypeID, &tg.FeedInterestCategories{
		Categories: []*tg.FeedInterestCategory{
			{ID: 3, Title: "Tech", Emoji: "wrench"},
			{ID: 4, Title: "Art", Flags: tg.Fields(1 << 1), EmojiDocumentID: 123456},
		},
		Selected: []int32{3},
	})

	categories, err := c.GetNewsfeedInterestCategories(context.Background())
	if err != nil {
		t.Fatalf("GetNewsfeedInterestCategories() error: %v", err)
	}
	if len(categories.Categories) != 2 || categories.Categories[0].ID != 3 || categories.Categories[0].Emoji != "wrench" {
		t.Fatalf("categories = %#v, want the two advertised categories", categories.Categories)
	}
	if categories.Categories[1].CustomEmojiID != 123456 {
		t.Errorf("category 1 custom emoji = %d, want 123456", categories.Categories[1].CustomEmojiID)
	}
	if len(categories.SelectedCategoryIDs) != 1 || categories.SelectedCategoryIDs[0] != 3 {
		t.Errorf("selected = %v, want [3]", categories.SelectedCategoryIDs)
	}

	inv.setResult(tg.FeedGetInterestCategoriesTypeID, &tg.FeedInterestCategoriesNotModified{})
	categories, err = c.GetNewsfeedInterestCategories(context.Background())
	if err != nil {
		t.Fatalf("GetNewsfeedInterestCategories(not modified) error: %v", err)
	}
	if len(categories.Categories) != 0 || len(categories.SelectedCategoryIDs) != 0 {
		t.Errorf("not-modified categories = %#v, want empty lists", categories)
	}

	inv.setResult(tg.FeedSetInterestCategoriesTypeID, &tg.BoolTrue{})
	if err := c.SetNewsfeedInterestCategories(context.Background(), []int32{3, 4}); err != nil {
		t.Fatalf("SetNewsfeedInterestCategories() error: %v", err)
	}
	if req, ok := inv.lastCall().(*tg.FeedSetInterestCategoriesRequest); !ok || len(req.CategoryIds) != 2 || req.CategoryIds[1] != 4 {
		t.Errorf("set request = %#v (%T), want categories [3 4]", req, inv.lastCall())
	}
}

func TestNewsfeedSettings(t *testing.T) {
	c, inv := newClientWithMock(t)
	settings := &tg.FeedSettings{OpenAdded: true}
	inv.setResult(tg.FeedGetSettingsTypeID, settings)
	inv.setResult(tg.FeedSetSelectedTabTypeID, settings)
	inv.setResult(tg.FeedSetExpandedViewTypeID, settings)
	inv.setResult(tg.FeedSetForYouSettingsTypeID, settings)

	if got, err := c.GetNewsfeedSettings(context.Background()); err != nil || got != settings {
		t.Errorf("GetNewsfeedSettings() = %#v, %v", got, err)
	}
	if got, err := c.SetNewsfeedSelectedTab(context.Background(), true); err != nil || got != settings {
		t.Errorf("SetNewsfeedSelectedTab() = %#v, %v", got, err)
	}
	if req, ok := inv.lastCall().(*tg.FeedSetSelectedTabRequest); !ok || !req.OpenAdded {
		t.Errorf("selected-tab request = %#v (%T), want the added-channels tab", req, inv.lastCall())
	}
	if got, err := c.SetNewsfeedExpandedView(context.Background(), false); err != nil || got != settings {
		t.Errorf("SetNewsfeedExpandedView() = %#v, %v", got, err)
	}
	if req, ok := inv.lastCall().(*tg.FeedSetExpandedViewRequest); !ok || req.ExpandedView {
		t.Errorf("expanded-view request = %#v (%T), want the compact view", req, inv.lastCall())
	}
	if got, err := c.SetNewsfeedForYouSettings(context.Background(), "de", []string{"en"}); err != nil || got != settings {
		t.Errorf("SetNewsfeedForYouSettings() = %#v, %v", got, err)
	}
	if req, ok := inv.lastCall().(*tg.FeedSetForYouSettingsRequest); !ok || req.TranslateToLang != "de" || len(req.DoNotTranslateLangs) != 1 {
		t.Errorf("for-you settings request = %#v (%T), want German with English excluded", req, inv.lastCall())
	}
}

func TestTranslateNewsfeedPosts(t *testing.T) {
	c, inv := newClientWithMock(t)
	text := &tg.TextWithEntities{Text: "Hallo"}
	inv.setResult(tg.FeedTranslatePostsTypeID, &tg.MessagesTranslateResult{Result: []*tg.TextWithEntities{text}})

	post := &tg.InputFeedPost{Peer: &tg.InputPeerChannel{ChannelID: 100, AccessHash: 20}, MsgID: 9}
	result, err := c.TranslateNewsfeedPosts(context.Background(), []tg.InputFeedPostClass{post}, "de")
	if err != nil {
		t.Fatalf("TranslateNewsfeedPosts() error: %v", err)
	}
	if len(result) != 1 || result[0] != text {
		t.Fatalf("result = %#v, want the translated post", result)
	}
	req, ok := inv.lastCall().(*tg.FeedTranslatePostsRequest)
	if !ok || req.ToLang != "de" || len(req.Posts) != 1 {
		t.Errorf("request = %#v (%T), want one post translated to German", req, inv.lastCall())
	}
}

func TestGetNewsfeedHiddenChannels(t *testing.T) {
	c, inv := newClientWithMock(t)
	inv.setResult(tg.FeedGetHiddenChannelsTypeID, &tg.FeedHiddenChannels{
		Count:      2,
		Items:      []*tg.FeedHiddenChannel{{Peer: &tg.PeerChannel{ChannelID: 100}, HiddenAt: 1700000000}},
		Chats:      []tg.ChatClass{&tg.Channel{ID: 100, AccessHash: 5, Title: "hidden"}},
		Users:      []tg.UserClass{},
		NextOffset: "next",
	})

	page, err := c.GetNewsfeedHiddenChannels(context.Background(), "hid", "", 0)
	if err != nil {
		t.Fatalf("GetNewsfeedHiddenChannels() error: %v", err)
	}
	if page.Count != 2 || page.NextOffset != "next" || len(page.Items) != 1 {
		t.Fatalf("page = %#v, want 1 of 2 hidden channels with a next offset", page)
	}
	if item := page.Items[0]; item.Chat == nil || item.Chat.Title != "hidden" || item.HiddenAt.Unix() != 1700000000 {
		t.Errorf("item 0 = %#v, want the hidden channel", item)
	}
	req, ok := inv.lastCall().(*tg.FeedGetHiddenChannelsRequest)
	if !ok || req.Query != "hid" || req.Limit != 100 {
		t.Errorf("request = %#v (%T), want query hid with the default limit", req, inv.lastCall())
	}
}

func TestSetNewsfeedChannelHidden(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(100, &tg.InputPeerChannel{ChannelID: 100, AccessHash: 20})
	inv.setResult(tg.FeedSetChannelHiddenTypeID, &tg.BoolTrue{})

	if err := c.SetNewsfeedChannelHidden(context.Background(), 100, true); err != nil {
		t.Fatalf("SetNewsfeedChannelHidden() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.FeedSetChannelHiddenRequest)
	if !ok || !req.Hidden || req.Channel == nil {
		t.Errorf("request = %#v (%T), want channel 100 hidden", req, inv.lastCall())
	}
}
