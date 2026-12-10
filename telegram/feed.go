package telegram

import (
	"context"
	"fmt"
	"time"

	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// newsfeedPageLimit is the largest page feed.getFeed answers with.
const newsfeedPageLimit = 100

// NewsfeedOption configures [FeedMethods.GetNewsfeed].
type NewsfeedOption struct {
	// ChatFolderID restricts the feed to the channels of that chat folder.
	// Zero includes all joined channels.
	ChatFolderID int32
	// FromPosition starts the listing at this post. Nil starts at the newest
	// post.
	FromPosition *types.NewsfeedPosition
	// FromReadPosition starts the listing at the last read post and ignores
	// FromPosition.
	FromReadPosition bool
	// Offset shifts the start relative to the initial position. Use -99 to -1
	// to include newer posts.
	Offset int
	// Limit is the maximum number of posts to return across all pages. Zero
	// returns the whole feed.
	Limit int
	// SourceSettings overrides which channels feed the listing: it can
	// exclude archived chats and restrict the listing to specific folders.
	SourceSettings *tg.FeedSourcesSettings
}

// GetNewsfeed returns channel posts from the newsfeed in reverse
// chronological order, fetching as many pages as needed to reach Limit.
//
// The feed includes joined channels that are hidden from the chat list. Pass
// a chat folder to list the posts of its channels only. Telegram controls the
// availability of the feed and may require Telegram Premium.
//
// To page manually, build the next NewsfeedPosition from the last returned
// message (Date, ChatID, ID) and pass it as FromPosition.
//
// Returns an error if:
//   - FromPosition names a peer that is not a channel
//   - the RPC call fails
//
// Example:
//
//	posts, err := client.GetNewsfeed(ctx, &telegram.NewsfeedOption{Limit: 250})
//	if err != nil {
//		log.Fatal(err)
//	}
//	for _, post := range posts {
//		fmt.Println(post.ChatID, post.ID, post.Text)
//	}
func (c *FeedMethods) GetNewsfeed(ctx context.Context, opts ...*NewsfeedOption) ([]*types.Message, error) {
	opt := getOptDef(&NewsfeedOption{}, opts...)
	c.Log.Debugf("GetNewsfeed folder=%d offset=%d limit=%d", opt.ChatFolderID, opt.Offset, opt.Limit)

	total := listingTotal(opt.Limit)
	// A negative offset asks for newer posts around the start position, so
	// the first page must be wide enough to hold them and the posts after it.
	pageLimit := total
	if pageLimit < -opt.Offset {
		pageLimit = -opt.Offset
	}
	pageLimit = min(pageLimit, newsfeedPageLimit)

	offset := opt.Offset
	fromReadPosition := opt.FromReadPosition
	var offsetPosition *tg.FeedPosition

	messages := make([]*types.Message, 0)
	for {
		position := offsetPosition
		if position == nil && opt.FromPosition != nil && !fromReadPosition {
			from, err := c.newsfeedPosition(ctx, *opt.FromPosition)
			if err != nil {
				return nil, err
			}
			position = from
		}
		result, err := c.Raw().FeedGetFeed(ctx, &tg.FeedGetFeedRequest{
			OffsetToMaxRead: fromReadPosition,
			FilterID:        opt.ChatFolderID,
			Settings:        opt.SourceSettings,
			OffsetPosition:  position,
			AddOffset:       int32(offset),
			Limit:           int32(pageLimit),
		})
		if err != nil {
			return nil, fmt.Errorf("get newsfeed: %w", err)
		}
		page, ok := result.(*tg.FeedFeedMessages)
		if !ok || len(page.Messages) == 0 {
			break
		}

		peerMap := types.NewPeerMapFromClasses(page.Users, page.Chats)
		// The listing continues from the last post of the page, skipped posts
		// included: a page that holds nothing else is the end of the feed.
		next := page.MinPosition
		for _, raw := range page.Messages {
			post, ok := newsfeedPostPosition(raw)
			if !ok {
				continue
			}
			next = post
			// The server may repeat the post the page starts at.
			if sameNewsfeedPosition(post, offsetPosition) {
				continue
			}
			if message := types.ParseMessage(raw, peerMap); message != nil {
				message.SetBinder(c)
				messages = append(messages, message)
			}
			if len(messages) >= total {
				return messages, nil
			}
		}
		if next == nil || sameNewsfeedPosition(next, offsetPosition) {
			break
		}

		offsetPosition = next
		fromReadPosition = false
		offset = 0
		// Telegram may include the starting post again on the next page.
		pageLimit = min(newsfeedPageLimit, total-len(messages)+1)
	}
	return messages, nil
}

// ReadNewsfeed marks the newsfeed as read up to the post at position. Pass a
// chat folder to mark only that folder's feed.
func (c *FeedMethods) ReadNewsfeed(ctx context.Context, position types.NewsfeedPosition, chatFolderID int32) error {
	c.Log.Debugf("ReadNewsfeed folder=%d", chatFolderID)
	maxPosition, err := c.newsfeedPosition(ctx, position)
	if err != nil {
		return err
	}
	_, err = c.Raw().FeedReadFeed(ctx, &tg.FeedReadFeedRequest{
		FilterID:    chatFolderID,
		MaxPosition: maxPosition,
	})
	if err != nil {
		return fmt.Errorf("read newsfeed: %w", err)
	}
	return nil
}

// GetRecommendedNewsfeed returns the recommended channel posts of the
// newsfeed. Pass refresh true when the user explicitly asks for a refresh.
// A zero limit asks for 100 posts.
//
// Telegram controls the availability of the feed and may require Telegram
// Premium.
func (c *FeedMethods) GetRecommendedNewsfeed(ctx context.Context, limit int, refresh bool) (*types.NewsfeedRecommendations, error) {
	c.Log.Debugf("GetRecommendedNewsfeed limit=%d refresh=%v", limit, refresh)
	result, err := c.Raw().FeedGetForYou(ctx, &tg.FeedGetForYouRequest{
		Refresh: refresh,
		Limit:   newsfeedRecommendationsLimit(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("get recommended newsfeed: %w", err)
	}
	return types.ParseNewsfeedRecommendations(result, c), nil
}

// SearchRecommendedNewsfeed returns the recommended channel posts of the
// newsfeed that match a search query. A zero limit asks for 100 posts.
func (c *FeedMethods) SearchRecommendedNewsfeed(ctx context.Context, query string, limit int) (*types.NewsfeedRecommendations, error) {
	c.Log.Debugf("SearchRecommendedNewsfeed limit=%d", limit)
	result, err := c.Raw().FeedGetForYou(ctx, &tg.FeedGetForYouRequest{
		Query: query,
		Limit: newsfeedRecommendationsLimit(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("search recommended newsfeed: %w", err)
	}
	return types.ParseNewsfeedRecommendations(result, c), nil
}

// newsfeedRecommendationsLimit is the limit of a recommendations request; the
// default of 100 posts is asked for when none is given.
func newsfeedRecommendationsLimit(limit int) int32 {
	if limit == 0 {
		return 100
	}
	return int32(limit)
}

// GetNewsfeedInterestCategories returns the interest categories used for
// newsfeed recommendations and the IDs of the categories the current user
// selected.
func (c *FeedMethods) GetNewsfeedInterestCategories(ctx context.Context) (*types.NewsfeedInterestCategories, error) {
	c.Log.Debug("GetNewsfeedInterestCategories")
	result, err := c.Raw().FeedGetInterestCategories(ctx, &tg.FeedGetInterestCategoriesRequest{})
	if err != nil {
		return nil, fmt.Errorf("get newsfeed interest categories: %w", err)
	}
	return types.ParseNewsfeedInterestCategories(result), nil
}

// SetNewsfeedInterestCategories replaces the interest categories of the
// current user with the given category IDs.
func (c *FeedMethods) SetNewsfeedInterestCategories(ctx context.Context, categoryIDs []int32) error {
	c.Log.Debugf("SetNewsfeedInterestCategories n=%d", len(categoryIDs))
	_, err := c.Raw().FeedSetInterestCategories(ctx, &tg.FeedSetInterestCategoriesRequest{
		CategoryIds: categoryIDs,
	})
	if err != nil {
		return fmt.Errorf("set newsfeed interest categories: %w", err)
	}
	return nil
}

// SetNewsfeedMessageInterest tells Telegram whether the user finds a
// recommended post interesting, to improve future recommendations.
func (c *FeedMethods) SetNewsfeedMessageInterest(ctx context.Context, chatID int64, messageID int32, isInteresting bool) error {
	c.Log.Debugf("SetNewsfeedMessageInterest chat_id=%d msg=%d interesting=%v", chatID, messageID, isInteresting)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return fmt.Errorf("resolve peer: %w", err)
	}
	if isInteresting {
		_, err = c.Raw().FeedLikePost(ctx, &tg.FeedLikePostRequest{Peer: peer, MsgID: messageID})
	} else {
		_, err = c.Raw().FeedDislikePost(ctx, &tg.FeedDislikePostRequest{Peer: peer, MsgID: messageID})
	}
	if err != nil {
		return fmt.Errorf("set newsfeed message interest: %w", err)
	}
	return nil
}

// GetNewsfeedSponsoredMessages returns the sponsored messages of the
// newsfeed and where to display them. Pass forRecommendations true for the
// recommendations feed and false for the regular channel feed.
//
// Fetch more after displaying the whole batch. When no messages are returned,
// wait until the user reopens the newsfeed before fetching again. If the user
// reaches the end of the feed before seeing any sponsored message, display
// the first one after the final post.
func (c *FeedMethods) GetNewsfeedSponsoredMessages(ctx context.Context, forRecommendations bool) (*types.NewsfeedSponsoredMessages, error) {
	c.Log.Debugf("GetNewsfeedSponsoredMessages for_you=%v", forRecommendations)
	result, err := c.Raw().FeedGetSponsoredMessages(ctx, &tg.FeedGetSponsoredMessagesRequest{
		ForYou: forRecommendations,
	})
	if err != nil {
		return nil, fmt.Errorf("get newsfeed sponsored messages: %w", err)
	}
	return types.ParseNewsfeedSponsoredMessages(result), nil
}

// ViewNewsfeedSponsoredMessage records a view of a sponsored newsfeed
// message. messageID is the ID of the sponsored message.
func (c *FeedMethods) ViewNewsfeedSponsoredMessage(ctx context.Context, messageID []byte) error {
	c.Log.Debug("ViewNewsfeedSponsoredMessage")
	_, err := c.Raw().MessagesViewSponsoredMessage(ctx, &tg.MessagesViewSponsoredMessageRequest{
		RandomID: messageID,
	})
	if err != nil {
		return fmt.Errorf("view newsfeed sponsored message: %w", err)
	}
	return nil
}

// ClickNewsfeedSponsoredMessage records that the user opened the advertised
// chat through a sponsored newsfeed message. Pass isMediaClick true when the
// click was on the media and fromFullscreen true when a video was expanded to
// full screen before the click. messageID is the ID of the sponsored message.
func (c *FeedMethods) ClickNewsfeedSponsoredMessage(ctx context.Context, messageID []byte, isMediaClick, fromFullscreen bool) error {
	c.Log.Debugf("ClickNewsfeedSponsoredMessage media=%v fullscreen=%v", isMediaClick, fromFullscreen)
	_, err := c.Raw().MessagesClickSponsoredMessage(ctx, &tg.MessagesClickSponsoredMessageRequest{
		Media:      isMediaClick,
		Fullscreen: fromFullscreen,
		RandomID:   messageID,
	})
	if err != nil {
		return fmt.Errorf("click newsfeed sponsored message: %w", err)
	}
	return nil
}

// ReportNewsfeedSponsoredMessage reports a sponsored newsfeed message to the
// Telegram moderators. Omit optionID for the initial request; when the result
// asks for an option, report again passing the chosen option's ID.
func (c *FeedMethods) ReportNewsfeedSponsoredMessage(ctx context.Context, messageID, optionID []byte) (*types.SponsoredMessageReportResult, error) {
	c.Log.Debug("ReportNewsfeedSponsoredMessage")
	result, err := c.Raw().MessagesReportSponsoredMessage(ctx, &tg.MessagesReportSponsoredMessageRequest{
		RandomID: messageID,
		Option:   optionID,
	})
	if err != nil {
		return nil, fmt.Errorf("report newsfeed sponsored message: %w", err)
	}
	return types.ParseSponsoredMessageReportResult(result), nil
}

// GetNewsfeedSettings returns the newsfeed settings of the current user.
func (c *FeedMethods) GetNewsfeedSettings(ctx context.Context) (*tg.FeedSettings, error) {
	c.Log.Debug("GetNewsfeedSettings")
	result, err := c.Raw().FeedGetSettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("get newsfeed settings: %w", err)
	}
	return result, nil
}

// SetNewsfeedSelectedTab selects the newsfeed tab that opens by default: the
// feed of newly added channels (openAdded true) or the feed of subscribed
// channels.
func (c *FeedMethods) SetNewsfeedSelectedTab(ctx context.Context, openAdded bool) (*tg.FeedSettings, error) {
	c.Log.Debugf("SetNewsfeedSelectedTab open_added=%v", openAdded)
	result, err := c.Raw().FeedSetSelectedTab(ctx, &tg.FeedSetSelectedTabRequest{
		OpenAdded: openAdded,
	})
	if err != nil {
		return nil, fmt.Errorf("set newsfeed selected tab: %w", err)
	}
	return result, nil
}

// SetNewsfeedExpandedView switches the newsfeed between the expanded and the
// compact view.
func (c *FeedMethods) SetNewsfeedExpandedView(ctx context.Context, expanded bool) (*tg.FeedSettings, error) {
	c.Log.Debugf("SetNewsfeedExpandedView expanded=%v", expanded)
	result, err := c.Raw().FeedSetExpandedView(ctx, &tg.FeedSetExpandedViewRequest{
		ExpandedView: expanded,
	})
	if err != nil {
		return nil, fmt.Errorf("set newsfeed expanded view: %w", err)
	}
	return result, nil
}

// SetNewsfeedForYouSettings sets the translation preferences of the
// recommendations feed: translateToLang is the target language (ISO 639-1)
// and doNotTranslateLangs lists source languages to leave untranslated.
func (c *FeedMethods) SetNewsfeedForYouSettings(ctx context.Context, translateToLang string, doNotTranslateLangs []string) (*tg.FeedSettings, error) {
	c.Log.Debugf("SetNewsfeedForYouSettings lang=%q", translateToLang)
	result, err := c.Raw().FeedSetForYouSettings(ctx, &tg.FeedSetForYouSettingsRequest{
		TranslateToLang:     translateToLang,
		DoNotTranslateLangs: doNotTranslateLangs,
	})
	if err != nil {
		return nil, fmt.Errorf("set newsfeed for you settings: %w", err)
	}
	return result, nil
}

// TranslateNewsfeedPosts translates the given posts into the target language
// and returns the translated texts in input order.
func (c *FeedMethods) TranslateNewsfeedPosts(ctx context.Context, posts []tg.InputFeedPostClass, toLang string) ([]*tg.TextWithEntities, error) {
	c.Log.Debugf("TranslateNewsfeedPosts n=%d", len(posts))
	result, err := c.Raw().FeedTranslatePosts(ctx, &tg.FeedTranslatePostsRequest{
		Posts:  posts,
		ToLang: toLang,
	})
	if err != nil {
		return nil, fmt.Errorf("translate newsfeed posts: %w", err)
	}
	return result.Result, nil
}

// NewsfeedHiddenChannel is a channel hidden from the newsfeed.
type NewsfeedHiddenChannel struct {
	// Chat is the hidden channel; nil when the server did not include it.
	Chat *types.Chat
	// HiddenAt is when the channel was hidden.
	HiddenAt time.Time
}

// NewsfeedHiddenChannelsPage is one page of the channels hidden from the
// newsfeed.
type NewsfeedHiddenChannelsPage struct {
	// Count is the total number of hidden channels.
	Count int32
	// Items are the hidden channels on this page.
	Items []NewsfeedHiddenChannel
	// NextOffset fetches the next page; empty on the last page.
	NextOffset string
}

// GetNewsfeedHiddenChannels lists the channels hidden from the newsfeed,
// newest first. Pass q to filter by channel name. A limit of 0 or less
// defaults to 100.
func (c *FeedMethods) GetNewsfeedHiddenChannels(ctx context.Context, q, offset string, limit int) (*NewsfeedHiddenChannelsPage, error) {
	c.Log.Debugf("GetNewsfeedHiddenChannels q=%q", q)
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	result, err := c.Raw().FeedGetHiddenChannels(ctx, &tg.FeedGetHiddenChannelsRequest{
		Query:  q,
		Offset: offset,
		Limit:  int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("get newsfeed hidden channels: %w", err)
	}
	peerMap := types.NewPeerMapFromClasses(result.Users, result.Chats)
	page := &NewsfeedHiddenChannelsPage{
		Count:      result.Count,
		Items:      make([]NewsfeedHiddenChannel, 0, len(result.Items)),
		NextOffset: result.NextOffset,
	}
	for _, item := range result.Items {
		page.Items = append(page.Items, NewsfeedHiddenChannel{
			Chat:     types.ParseChatFromPeer(item.Peer, peerMap),
			HiddenAt: time.Unix(int64(item.HiddenAt), 0),
		})
	}
	return page, nil
}

// SetNewsfeedChannelHidden hides a channel from the newsfeed, or shows it
// again when hidden is false.
func (c *FeedMethods) SetNewsfeedChannelHidden(ctx context.Context, chatID int64, hidden bool) error {
	c.Log.Debugf("SetNewsfeedChannelHidden chat_id=%d hidden=%v", chatID, hidden)
	channel, err := resolveChannelID(ctx, c.Client, chatID)
	if err != nil {
		return fmt.Errorf("resolve channel: %w", err)
	}
	_, err = c.Raw().FeedSetChannelHidden(ctx, &tg.FeedSetChannelHiddenRequest{
		Channel: channel,
		Hidden:  hidden,
	})
	if err != nil {
		return fmt.Errorf("set newsfeed channel hidden: %w", err)
	}
	return nil
}

// newsfeedPosition converts a newsfeed position into its wire form, resolving
// the channel it refers to.
func (c *FeedMethods) newsfeedPosition(ctx context.Context, position types.NewsfeedPosition) (*tg.FeedPosition, error) {
	peer, err := resolvePeer(ctx, c.Client, position.ChatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}
	var channelID int64
	switch p := peer.(type) {
	case *tg.InputPeerChannel:
		channelID = p.ChannelID
	case *tg.InputPeerChannelFromMessage:
		channelID = p.ChannelID
	default:
		return nil, fmt.Errorf("newsfeed position %d: %w", position.ChatID, ErrNewsfeedNotChannel)
	}
	return &tg.FeedPosition{
		Date: int32(position.Date.Unix()),
		Peer: &tg.PeerChannel{ChannelID: channelID},
		ID:   position.MessageID,
	}, nil
}

// newsfeedPostPosition returns the feed position of a post on the wire. Empty
// slots have no position.
func newsfeedPostPosition(raw tg.MessageClass) (*tg.FeedPosition, bool) {
	switch post := raw.(type) {
	case *tg.Message:
		return &tg.FeedPosition{Date: post.Date, Peer: post.PeerID, ID: post.ID}, true
	case *tg.MessageService:
		return &tg.FeedPosition{Date: post.Date, Peer: post.PeerID, ID: post.ID}, true
	}
	return nil, false
}

// sameNewsfeedPosition reports whether two wire positions locate the same
// post.
func sameNewsfeedPosition(a, b *tg.FeedPosition) bool {
	if a == nil || b == nil || a.ID != b.ID || a.Date != b.Date {
		return false
	}
	aChannel, aOK := a.Peer.(*tg.PeerChannel)
	bChannel, bOK := b.Peer.(*tg.PeerChannel)
	return aOK == bOK && (!aOK || aChannel.ChannelID == bChannel.ChannelID)
}
