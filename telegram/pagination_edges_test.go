package telegram

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/mtgo-labs/mtgo/tg"
)

// feedPageEndingAt is a feed page whose oldest post is the given one. The
// server names it even on a page that holds no post.
func feedPageEndingAt(oldest *tg.FeedPosition, posts ...tg.MessageClass) *tg.FeedFeedMessages {
	return &tg.FeedFeedMessages{Messages: posts, MinPosition: oldest, Chats: []tg.ChatClass{}, Users: []tg.UserClass{}}
}

func TestGetNewsfeed_ZeroLimitReadsTheWholeFeed(t *testing.T) {
	c, inv := newClientWithQueue(t,
		feedPage(&tg.MessageEmpty{ID: 11}, feedPost(10, 100, 100, "first"), feedPost(9, 99, 100, "second")),
		feedPage(feedPost(9, 99, 100, "second"), feedPost(8, 98, 100, "third"), feedPost(7, 97, 100, "fourth")),
		feedPageEndingAt(&tg.FeedPosition{Date: 97, Peer: &tg.PeerChannel{ChannelID: 100}, ID: 7}),
	)

	posts, err := c.GetNewsfeed(context.Background())
	if err != nil {
		t.Fatalf("GetNewsfeed() error: %v", err)
	}
	if got := feedMessageIDs(posts); !slices.Equal(got, []int32{10, 9, 8, 7}) {
		t.Fatalf("post IDs = %v, want [10 9 8 7]", got)
	}
	// The empty last page ends the feed, position or not.
	if inv.callCount() != 3 {
		t.Fatalf("RPC calls = %d, want 3", inv.callCount())
	}
	for i, want := range []struct {
		id   int32
		date int32
	}{{0, 0}, {9, 99}, {7, 97}} {
		req, ok := inv.callAt(t, i).(*tg.FeedGetFeedRequest)
		if !ok {
			t.Fatalf("call %d = %T, want FeedGetFeedRequest", i, inv.callAt(t, i))
		}
		if req.Limit != 100 {
			t.Errorf("call %d: Limit = %d, want a page of 100", i, req.Limit)
		}
		if i > 0 {
			assertFeedPosition(t, req.OffsetPosition, want.date, 100, want.id)
		}
	}
}

func TestGetNewsfeed_StopsWhenThePageHoldsOnlyTheStartPost(t *testing.T) {
	start := &tg.FeedPosition{Date: 99, Peer: &tg.PeerChannel{ChannelID: 100}, ID: 9}
	c, inv := newClientWithQueue(t,
		feedPage(feedPost(10, 100, 100, "first"), feedPost(9, 99, 100, "second")),
		feedPageEndingAt(start, feedPost(9, 99, 100, "second")),
	)

	posts, err := c.GetNewsfeed(context.Background(), &NewsfeedOption{Limit: 0})
	if err != nil {
		t.Fatalf("GetNewsfeed() error: %v", err)
	}
	if got := feedMessageIDs(posts); !slices.Equal(got, []int32{10, 9}) {
		t.Fatalf("post IDs = %v, want [10 9]", got)
	}
	if inv.callCount() != 2 {
		t.Fatalf("RPC calls = %d, want 2: a page that moves nowhere is the end of the feed", inv.callCount())
	}
}

func TestGetNewsfeed_NegativeLimitKeepsOnePost(t *testing.T) {
	c, inv := newClientWithQueue(t, feedPage(feedPost(10, 100, 100, "first"), feedPost(9, 99, 100, "second")))

	posts, err := c.GetNewsfeed(context.Background(), &NewsfeedOption{Limit: -3})
	if err != nil {
		t.Fatalf("GetNewsfeed() error: %v", err)
	}
	if got := feedMessageIDs(posts); !slices.Equal(got, []int32{10}) {
		t.Fatalf("post IDs = %v, want the first post alone", got)
	}
	if inv.callCount() != 1 {
		t.Fatalf("RPC calls = %d, want 1", inv.callCount())
	}
	if req, ok := inv.lastCall().(*tg.FeedGetFeedRequest); !ok || req.Limit != 0 {
		t.Errorf("request = %#v, want a page of max(-3, -0) = 0 posts", inv.lastCall())
	}
}

func TestGetChatHistory_NegativeLimitKeepsOneMessage(t *testing.T) {
	c, inv := newClientWithQueue(t, pagedPage(30, 20, 10))
	c.CachePeer(pagedChatID, &tg.InputPeerChannel{ChannelID: pagedChatID, AccessHash: pagedChatHash})

	messages, err := c.GetChatHistory(context.Background(), pagedChatID, -2, 0)
	if err != nil {
		t.Fatalf("GetChatHistory() error: %v", err)
	}
	// The limit reaches the server as given; a page that comes back anyway
	// is cut to its first message.
	if got := pagedMessageIDs(messages); !slices.Equal(got, []int32{30}) {
		t.Fatalf("message IDs = %v, want [30]", got)
	}
	if req, ok := inv.lastCall().(*tg.MessagesGetHistoryRequest); !ok || req.Limit != -2 {
		t.Errorf("request = %#v, want the limit of -2 sent as given", inv.lastCall())
	}
	if inv.callCount() != 1 {
		t.Errorf("RPC calls = %d, want 1", inv.callCount())
	}
}

func TestTrimListing_NegativeLimitKeepsOneItem(t *testing.T) {
	items := []int{1, 2, 3}
	if got := trimListing(items, -2); !slices.Equal(got, []int{1}) {
		t.Errorf("trimListing(-2) = %v, want [1]", got)
	}
	if got := trimListing(items, 2); !slices.Equal(got, []int{1, 2}) {
		t.Errorf("trimListing(2) = %v, want [1 2]", got)
	}
	if got := trimListing(items[:1], -2); !slices.Equal(got, []int{1}) {
		t.Errorf("trimListing of one item = %v, want [1]", got)
	}
}

func TestGetForumTopics_ContinuesAfterATopicWhoseTopMessageIsGone(t *testing.T) {
	c, inv := newClientWithQueue(t,
		&tg.MessagesForumTopics{
			Count:    1000,
			Topics:   []tg.ForumTopicClass{&tg.ForumTopic{ID: 30, Date: 12345, TopMessage: 300, Title: "topic 30"}},
			Messages: []tg.MessageClass{&tg.MessageEmpty{ID: 300}},
			Chats:    []tg.ChatClass{&tg.Channel{ID: pagedChatID, AccessHash: pagedChatHash, Title: "Forum"}},
			Users:    []tg.UserClass{},
		},
		&tg.MessagesForumTopics{},
	)
	c.CachePeer(pagedChatID, &tg.InputPeerChannel{ChannelID: pagedChatID, AccessHash: pagedChatHash})

	topics, err := c.GetForumTopics(context.Background(), pagedChatID, "", 0, 0, 0)
	if err != nil {
		t.Fatalf("GetForumTopics() error: %v", err)
	}
	if got := topicIDs(topics); !slices.Equal(got, []int32{30}) {
		t.Fatalf("topic IDs = %v, want [30]", got)
	}
	if inv.callCount() != 2 {
		t.Fatalf("RPC calls = %d, want 2: the page and the empty one after it", inv.callCount())
	}
	// The next page continues after the topic and its top message; a top
	// message the page does not carry is dated by its topic.
	req, ok := inv.callAt(t, 1).(*tg.MessagesGetForumTopicsRequest)
	if !ok {
		t.Fatalf("call 1 = %T, want MessagesGetForumTopicsRequest", inv.callAt(t, 1))
	}
	if req.OffsetTopic != 30 || req.OffsetID != 300 || req.OffsetDate != 12345 {
		t.Errorf("call 1 = offset topic %d, message %d of date %d, want topic 30, message 300 of date 12345",
			req.OffsetTopic, req.OffsetID, req.OffsetDate)
	}
}

func TestGetArchivedStories_MovesPastDeletedStories(t *testing.T) {
	c, inv := newClientWithMock(t)
	c.CachePeer(10, &tg.InputPeerUser{UserID: 10, AccessHash: 20})
	inv.setResultPages(tg.StoriesGetStoriesArchiveTypeID,
		&tg.StoriesStories{Stories: []tg.StoryItemClass{&tg.StoryItemDeleted{ID: 5}}, Chats: []tg.ChatClass{}, Users: []tg.UserClass{}},
		&tg.StoriesStories{
			Stories: []tg.StoryItemClass{&tg.StoryItem{ID: 4}},
			Chats:   []tg.ChatClass{},
			Users:   []tg.UserClass{&tg.User{ID: 10, FirstName: "Ann"}},
		},
		&tg.StoriesStories{})

	stories, err := c.GetArchivedStories(context.Background(), 10, 0, 0)
	if err != nil {
		t.Fatalf("GetArchivedStories() error: %v", err)
	}
	// A page of deleted stories is not an empty one: the listing goes on.
	if len(stories) != 1 || stories[0].ID != 4 {
		t.Fatalf("stories = %+v, want story 4 from the page after the deleted one", stories)
	}
	if inv.callCount() != 3 {
		t.Fatalf("RPC calls = %d, want 3", inv.callCount())
	}
	req, ok := inv.callAt(t, 1).(*tg.StoriesGetStoriesArchiveRequest)
	if !ok || req.OffsetID != 5 {
		t.Errorf("call 1 = %#v, want the listing to continue after story 5", inv.callAt(t, 1))
	}
}

func TestImporterOffsetUser(t *testing.T) {
	users := []tg.UserClass{&tg.User{ID: 7, AccessHash: 70}, &tg.UserEmpty{ID: 8}}
	tests := []struct {
		name string
		id   int64
		want tg.InputUserClass
	}{
		{"a user of the page", 7, &tg.InputUser{UserID: 7, AccessHash: 70}},
		{"a deleted account", 8, &tg.InputUser{UserID: 8}},
		{"a user the page leaves out", 9, &tg.InputUser{UserID: 9}},
	}
	for _, test := range tests {
		if got := importerOffsetUser(users, test.id); !reflect.DeepEqual(got, test.want) {
			t.Errorf("importerOffsetUser(%s) = %#v, want %#v", test.name, got, test.want)
		}
	}
}

func TestGetChatInviteLinkJoiners_ContinuesAfterAUserThePageLeavesOut(t *testing.T) {
	c, inv := newClientWithQueue(t,
		&tg.MessagesChatInviteImporters{
			Importers: []*tg.ChatInviteImporter{{UserID: 7, Date: 1700000000}, {UserID: 8, Date: 1700000001}},
			Users:     []tg.UserClass{&tg.User{ID: 7, FirstName: "Ann"}},
		},
		&tg.MessagesChatInviteImporters{
			Importers: []*tg.ChatInviteImporter{{UserID: 9, Date: 1700000002}},
			Users:     []tg.UserClass{&tg.User{ID: 9, FirstName: "Cy"}},
		},
		&tg.MessagesChatInviteImporters{},
	)
	c.CachePeer(testForumChat, &tg.InputPeerChannel{ChannelID: 200, AccessHash: 7})

	joiners, err := c.GetChatInviteLinkJoiners(t.Context(), testForumChat, "https://t.me/+abc", 0)
	if err != nil {
		t.Fatalf("GetChatInviteLinkJoiners() error: %v", err)
	}
	if got := []int64{joiners[0].UserID, joiners[1].UserID, joiners[2].UserID}; len(joiners) != 3 || !slices.Equal(got, []int64{7, 8, 9}) {
		t.Fatalf("joiners = %+v, want the three of both pages", joiners)
	}
	if inv.callCount() != 3 {
		t.Fatalf("RPC calls = %d, want 3", inv.callCount())
	}
	// The page after the one that leaves out its last user starts at that
	// user, not at the beginning of the listing.
	req, ok := inv.callAt(t, 1).(*tg.MessagesGetChatInviteImportersRequest)
	if !ok {
		t.Fatalf("call 1 = %T, want MessagesGetChatInviteImportersRequest", inv.callAt(t, 1))
	}
	user, ok := req.OffsetUser.(*tg.InputUser)
	if !ok || user.UserID != 8 || req.OffsetDate != 1700000001 {
		t.Errorf("call 1 continues at %s / date %d, want user 8 / date 1700000001", req.OffsetUser, req.OffsetDate)
	}
}

func TestSearchStickersByEmoji_StartOffset(t *testing.T) {
	c, inv := newClientWithQueue(t, &tg.MessagesFoundStickers{Stickers: []tg.DocumentClass{stickerDocument(3, "😀")}})

	stickers, err := c.SearchStickersByEmoji(context.Background(), []string{"😀"},
		&SearchStickersByEmojiOption{Offset: 40, Limit: 1})
	if err != nil {
		t.Fatalf("SearchStickersByEmoji() error: %v", err)
	}
	if len(stickers) != 1 || inv.callCount() != 1 {
		t.Fatalf("stickers = %d in %d calls, want 1 in 1 call", len(stickers), inv.callCount())
	}
	if req, ok := inv.lastCall().(*tg.MessagesSearchStickersRequest); !ok || req.Offset != 40 || req.Limit != 1 {
		t.Errorf("request = %#v, want offset 40 with limit 1", inv.lastCall())
	}
}
