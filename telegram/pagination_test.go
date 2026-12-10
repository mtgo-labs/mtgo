package telegram

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

const (
	pagedChatID   = 10
	pagedChatHash = 20
)

// pagedMessage is a channel post whose date equals its ID, so that the pages
// of a listing can be told apart by every cursor the listings use.
func pagedMessage(id int32) *tg.Message {
	return &tg.Message{ID: id, Date: id, PeerID: &tg.PeerChannel{ChannelID: pagedChatID}, Message: fmt.Sprintf("message %d", id)}
}

// pagedIDs lists IDs from up to down (up < down) or the other way round.
func pagedIDs(up, down int32) []int32 {
	ids := make([]int32, 0, max(up, down)-min(up, down)+1)
	for id := up; ; {
		ids = append(ids, id)
		if id == down {
			return ids
		}
		if up < down {
			id++
		} else {
			id--
		}
	}
}

// pagedPage is a page of a message listing that carries the channel of the
// paged messages, so that it can be resolved as an offset peer.
func pagedPage(ids ...int32) *tg.MessagesMessagesSlice {
	page := &tg.MessagesMessagesSlice{
		Count: 1000,
		Chats: []tg.ChatClass{&tg.Channel{ID: pagedChatID, AccessHash: pagedChatHash}},
		Users: []tg.UserClass{},
	}
	for _, id := range ids {
		page.Messages = append(page.Messages, pagedMessage(id))
	}
	return page
}

// pagedMessageIDs returns the IDs of a message listing in order.
func pagedMessageIDs(messages []*types.Message) []int32 {
	ids := make([]int32, 0, len(messages))
	for _, message := range messages {
		ids = append(ids, message.ID)
	}
	return ids
}

func TestGetChatHistory_Limits(t *testing.T) {
	// Three full pages of ten posts, then an empty one.
	pages := func() []tg.TLObject {
		return []tg.TLObject{pagedPage(pagedIDs(100, 91)...), pagedPage(pagedIDs(90, 81)...), pagedPage(pagedIDs(80, 71)...), pagedPage()}
	}
	tests := []struct {
		name  string
		limit int
		want  []int32
		calls int
	}{
		{"zero limit reads everything", 0, pagedIDs(100, 71), 4},
		{"limit one", 1, pagedIDs(100, 100), 1},
		{"limit below the page size", 7, pagedIDs(100, 94), 1},
		{"limit equal to the page size", 10, pagedIDs(100, 91), 1},
		{"limit over one page", 11, pagedIDs(100, 90), 2},
		{"limit over two pages", 25, pagedIDs(100, 76), 3},
		{"limit beyond the end", 500, pagedIDs(100, 71), 4},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c, inv := newClientWithQueue(t, pages()...)
			c.CachePeer(pagedChatID, &tg.InputPeerChannel{ChannelID: pagedChatID, AccessHash: pagedChatHash})

			messages, err := c.GetChatHistory(context.Background(), pagedChatID, test.limit, 0)
			if err != nil {
				t.Fatalf("GetChatHistory(limit %d) error: %v", test.limit, err)
			}
			if got := pagedMessageIDs(messages); !slices.Equal(got, test.want) {
				t.Fatalf("message IDs = %v, want %v", got, test.want)
			}
			if inv.callCount() != test.calls {
				t.Fatalf("RPC calls = %d, want %d", inv.callCount(), test.calls)
			}
			for i := range test.calls {
				req, ok := inv.callAt(t, i).(*tg.MessagesGetHistoryRequest)
				if !ok {
					t.Fatalf("call %d = %T, want a history request", i, inv.callAt(t, i))
				}
				// Every page asks for min(100, limit) posts, a whole page when
				// the limit is zero.
				if want := int32(min(100, listingTotal(test.limit))); req.Limit != want {
					t.Errorf("call %d: Limit = %d, want %d", i, req.Limit, want)
				}
				var wantOffset int32
				if i > 0 {
					wantOffset = test.want[min(i*10, len(test.want))-1]
				}
				if req.OffsetID != wantOffset {
					t.Errorf("call %d: OffsetID = %d, want %d", i, req.OffsetID, wantOffset)
				}
			}
		})
	}
}

func TestGetChatHistory_EmptyChat(t *testing.T) {
	c, inv := newClientWithQueue(t, pagedPage())
	c.CachePeer(pagedChatID, &tg.InputPeerChannel{ChannelID: pagedChatID, AccessHash: pagedChatHash})

	messages, err := c.GetChatHistory(context.Background(), pagedChatID, 0, 0)
	if err != nil {
		t.Fatalf("GetChatHistory() error: %v", err)
	}
	if len(messages) != 0 {
		t.Fatalf("messages = %v, want none", pagedMessageIDs(messages))
	}
	if inv.callCount() != 1 {
		t.Fatalf("RPC calls = %d, want 1", inv.callCount())
	}
}

func TestGetChatHistory_Options(t *testing.T) {
	c, inv := newClientWithQueue(t, pagedPage(pagedIDs(60, 51)...), pagedPage())
	c.CachePeer(pagedChatID, &tg.InputPeerChannel{ChannelID: pagedChatID, AccessHash: pagedChatHash})

	messages, err := c.GetChatHistory(context.Background(), pagedChatID, 0, 0, &params.GetChatHistory{
		Offset:     3,
		OffsetDate: 1000,
		MinID:      50,
		MaxID:      60,
	})
	if err != nil {
		t.Fatalf("GetChatHistory() error: %v", err)
	}
	if got := pagedMessageIDs(messages); !slices.Equal(got, pagedIDs(60, 51)) {
		t.Fatalf("message IDs = %v, want the ten posts in range", got)
	}
	for i := range inv.callCount() {
		req, ok := inv.callAt(t, i).(*tg.MessagesGetHistoryRequest)
		if !ok {
			t.Fatalf("call %d = %T, want a history request", i, inv.callAt(t, i))
		}
		// The bounds are inclusive for the caller; the listing starts right
		// above the upper bound and keeps the offset on every page.
		if req.MinID != 49 || req.MaxID != 61 || req.OffsetDate != 1000 || req.AddOffset != 3 {
			t.Errorf("call %d = OffsetID %d MinID %d MaxID %d OffsetDate %d AddOffset %d, want the bounds shifted by one", i, req.OffsetID, req.MinID, req.MaxID, req.OffsetDate, req.AddOffset)
		}
	}
	first, _ := inv.callAt(t, 0).(*tg.MessagesGetHistoryRequest)
	second, _ := inv.callAt(t, 1).(*tg.MessagesGetHistoryRequest)
	if first.OffsetID != 61 || second.OffsetID != 51 {
		t.Errorf("OffsetIDs = %d then %d, want 61 then 51", first.OffsetID, second.OffsetID)
	}
}

func TestGetChatHistory_StartOffsetID(t *testing.T) {
	c, inv := newClientWithQueue(t, pagedPage(pagedIDs(60, 51)...), pagedPage())
	c.CachePeer(pagedChatID, &tg.InputPeerChannel{ChannelID: pagedChatID, AccessHash: pagedChatHash})

	if _, err := c.GetChatHistory(context.Background(), pagedChatID, 0, 61); err != nil {
		t.Fatalf("GetChatHistory() error: %v", err)
	}
	req, ok := inv.callAt(t, 0).(*tg.MessagesGetHistoryRequest)
	if !ok || req.OffsetID != 61 {
		t.Fatalf("request = %#v, want the listing to start at message 61", inv.callAt(t, 0))
	}
}

func TestGetChatHistory_Reverse(t *testing.T) {
	// The server pages stay newest first; the listing flips their order.
	c, inv := newClientWithQueue(t, pagedPage(pagedIDs(59, 50)...), pagedPage(pagedIDs(69, 60)...), pagedPage())
	c.CachePeer(pagedChatID, &tg.InputPeerChannel{ChannelID: pagedChatID, AccessHash: pagedChatHash})

	messages, err := c.GetChatHistory(context.Background(), pagedChatID, 0, 0, &params.GetChatHistory{Reverse: true, MinID: 50})
	if err != nil {
		t.Fatalf("GetChatHistory(reverse) error: %v", err)
	}
	if got := pagedMessageIDs(messages); !slices.Equal(got, pagedIDs(50, 69)) {
		t.Fatalf("message IDs = %v, want the posts oldest first", got)
	}
	var offsets []int32
	for i := range inv.callCount() {
		req, ok := inv.callAt(t, i).(*tg.MessagesGetHistoryRequest)
		if !ok {
			t.Fatalf("call %d = %T, want a history request", i, inv.callAt(t, i))
		}
		// The offset is shifted by the page size and the lower bound opens the
		// listing; each page starts right above the newest message seen.
		if req.AddOffset != -100 || req.MinID != 49 {
			t.Errorf("call %d: AddOffset = %d MinID %d, want -100 and 49", i, req.AddOffset, req.MinID)
		}
		offsets = append(offsets, req.OffsetID)
	}
	if want := []int32{49, 60, 70}; !slices.Equal(offsets, want) {
		t.Errorf("OffsetIDs = %v, want %v", offsets, want)
	}
}

func TestGetChatHistory_ReverseFromStart(t *testing.T) {
	c, inv := newClientWithQueue(t, pagedPage(pagedIDs(10, 1)...), pagedPage())
	c.CachePeer(pagedChatID, &tg.InputPeerChannel{ChannelID: pagedChatID, AccessHash: pagedChatHash})

	messages, err := c.GetChatHistory(context.Background(), pagedChatID, 0, 0, &params.GetChatHistory{Reverse: true, Offset: 5})
	if err != nil {
		t.Fatalf("GetChatHistory(reverse) error: %v", err)
	}
	if got := pagedMessageIDs(messages); !slices.Equal(got, pagedIDs(1, 10)) {
		t.Fatalf("message IDs = %v, want the posts oldest first", got)
	}
	req, ok := inv.callAt(t, 0).(*tg.MessagesGetHistoryRequest)
	if !ok || req.OffsetID != 1 || req.AddOffset != 5-100 {
		t.Fatalf("request = %#v, want the listing to start at the first message", inv.callAt(t, 0))
	}
}

func TestGetDiscussionReplies_Limits(t *testing.T) {
	pages := func() []tg.TLObject {
		return []tg.TLObject{pagedPage(pagedIDs(100, 91)...), pagedPage(pagedIDs(90, 81)...), pagedPage()}
	}
	tests := []struct {
		name  string
		limit int
		want  []int32
		calls int
	}{
		{"zero limit reads everything", 0, pagedIDs(100, 81), 3},
		{"limit one", 1, pagedIDs(100, 100), 1},
		{"limit equal to the page size", 10, pagedIDs(100, 91), 1},
		{"limit over one page", 15, pagedIDs(100, 86), 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c, inv := newClientWithQueue(t, pages()...)
			c.CachePeer(pagedChatID, &tg.InputPeerChannel{ChannelID: pagedChatID, AccessHash: pagedChatHash})

			messages, err := c.GetDiscussionReplies(context.Background(), pagedChatID, 500, test.limit, 0)
			if err != nil {
				t.Fatalf("GetDiscussionReplies(limit %d) error: %v", test.limit, err)
			}
			if got := pagedMessageIDs(messages); !slices.Equal(got, test.want) {
				t.Fatalf("message IDs = %v, want %v", got, test.want)
			}
			if inv.callCount() != test.calls {
				t.Fatalf("RPC calls = %d, want %d", inv.callCount(), test.calls)
			}
			for i := range test.calls {
				req, ok := inv.callAt(t, i).(*tg.MessagesGetRepliesRequest)
				if !ok || req.MsgID != 500 {
					t.Fatalf("call %d = %#v, want the replies to message 500", i, inv.callAt(t, i))
				}
				// Pages advance by the number of replies returned so far.
				if want := int32(min(100, listingTotal(test.limit))); req.Limit != want || req.AddOffset != int32(min(i*10, len(test.want))) || req.OffsetID != 0 {
					t.Errorf("call %d: Limit %d AddOffset %d OffsetID %d, want %d, %d and 0", i, req.Limit, req.AddOffset, req.OffsetID, want, min(i*10, len(test.want)))
				}
			}
		})
	}
}

func TestGetDiscussionReplies_StartOffsetID(t *testing.T) {
	c, inv := newClientWithQueue(t, pagedPage(pagedIDs(100, 91)...), pagedPage(pagedIDs(90, 81)...), pagedPage())
	c.CachePeer(pagedChatID, &tg.InputPeerChannel{ChannelID: pagedChatID, AccessHash: pagedChatHash})

	messages, err := c.GetDiscussionReplies(context.Background(), pagedChatID, 500, 0, 95)
	if err != nil {
		t.Fatalf("GetDiscussionReplies() error: %v", err)
	}
	if got := pagedMessageIDs(messages); !slices.Equal(got, pagedIDs(100, 81)) {
		t.Fatalf("message IDs = %v, want both pages", got)
	}
	for i, want := range []int32{0, 10} {
		req, ok := inv.callAt(t, i).(*tg.MessagesGetRepliesRequest)
		if !ok || req.OffsetID != 95 || req.AddOffset != want {
			t.Errorf("call %d = OffsetID %d AddOffset %d, want 95 and %d", i, req.OffsetID, req.AddOffset, want)
		}
	}
}

func TestSearchMessages_Limits(t *testing.T) {
	pages := func() []tg.TLObject {
		return []tg.TLObject{pagedPage(pagedIDs(100, 91)...), pagedPage(pagedIDs(90, 81)...), pagedPage()}
	}
	tests := []struct {
		name  string
		limit int
		want  []int32
		calls int
	}{
		{"zero limit reads everything", 0, pagedIDs(100, 81), 3},
		{"limit one", 1, pagedIDs(100, 100), 1},
		{"limit equal to the page size", 10, pagedIDs(100, 91), 1},
		{"limit over one page", 12, pagedIDs(100, 89), 2},
		{"negative limit counts like its absolute value", -12, pagedIDs(100, 89), 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c, inv := newClientWithQueue(t, pages()...)
			c.CachePeer(pagedChatID, &tg.InputPeerChannel{ChannelID: pagedChatID, AccessHash: pagedChatHash})

			messages, err := c.SearchMessages(context.Background(), pagedChatID, "query", &SearchMessagesOption{Limit: test.limit})
			if err != nil {
				t.Fatalf("SearchMessages(limit %d) error: %v", test.limit, err)
			}
			if got := pagedMessageIDs(messages); !slices.Equal(got, test.want) {
				t.Fatalf("message IDs = %v, want %v", got, test.want)
			}
			if inv.callCount() != test.calls {
				t.Fatalf("RPC calls = %d, want %d", inv.callCount(), test.calls)
			}
			for i := range test.calls {
				req, ok := inv.callAt(t, i).(*tg.MessagesSearchRequest)
				if !ok || req.Q != "query" {
					t.Fatalf("call %d = %#v, want the search request", i, inv.callAt(t, i))
				}
				// Pages advance by the sequential offset alone.
				if want := int32(min(100, absListingTotal(test.limit))); req.Limit != want || req.AddOffset != int32(min(i*10, len(test.want))) || req.OffsetID != 0 {
					t.Errorf("call %d: Limit %d AddOffset %d OffsetID %d, want %d, %d and 0", i, req.Limit, req.AddOffset, req.OffsetID, want, min(i*10, len(test.want)))
				}
			}
		})
	}
}

func TestSearchMessages_PagingOptions(t *testing.T) {
	c, inv := newClientWithQueue(t, pagedPage(pagedIDs(100, 91)...), pagedPage(pagedIDs(90, 81)...), pagedPage())
	c.CachePeer(pagedChatID, &tg.InputPeerChannel{ChannelID: pagedChatID, AccessHash: pagedChatHash})

	messages, err := c.SearchMessages(context.Background(), pagedChatID, "query", &SearchMessagesOption{
		Offset:   5,
		OffsetID: 101,
		MinID:    80,
		MaxID:    101,
		MinDate:  1000,
		MaxDate:  2000,
	})
	if err != nil {
		t.Fatalf("SearchMessages() error: %v", err)
	}
	if got := pagedMessageIDs(messages); !slices.Equal(got, pagedIDs(100, 81)) {
		t.Fatalf("message IDs = %v, want both pages", got)
	}
	for i, wantOffset := range []int32{5, 15} {
		req, ok := inv.callAt(t, i).(*tg.MessagesSearchRequest)
		if !ok {
			t.Fatalf("call %d = %T, want a search request", i, inv.callAt(t, i))
		}
		// The bounds and the starting message are passed through as given.
		if req.AddOffset != wantOffset || req.OffsetID != 101 || req.MinID != 80 || req.MaxID != 101 || req.MinDate != 1000 || req.MaxDate != 2000 {
			t.Errorf("call %d = AddOffset %d OffsetID %d MinID %d MaxID %d MinDate %d MaxDate %d, want AddOffset %d and the options as given",
				i, req.AddOffset, req.OffsetID, req.MinID, req.MaxID, req.MinDate, req.MaxDate, wantOffset)
		}
	}
}

func TestSearchGlobal_Limits(t *testing.T) {
	pages := func() []tg.TLObject {
		return []tg.TLObject{pagedPage(pagedIDs(100, 91)...), pagedPage(pagedIDs(90, 81)...), pagedPage()}
	}
	tests := []struct {
		name  string
		limit int
		want  []int32
		calls int
	}{
		{"zero limit reads everything", 0, pagedIDs(100, 81), 3},
		{"limit one", 1, pagedIDs(100, 100), 1},
		{"limit equal to the page size", 10, pagedIDs(100, 91), 1},
		{"limit over one page", 12, pagedIDs(100, 89), 2},
		{"negative limit counts like its absolute value", -12, pagedIDs(100, 89), 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c, inv := newClientWithQueue(t, pages()...)

			messages, err := c.SearchGlobal(context.Background(), "query", &SearchGlobalOption{Limit: test.limit})
			if err != nil {
				t.Fatalf("SearchGlobal(limit %d) error: %v", test.limit, err)
			}
			if got := pagedMessageIDs(messages); !slices.Equal(got, test.want) {
				t.Fatalf("message IDs = %v, want %v", got, test.want)
			}
			if inv.callCount() != test.calls {
				t.Fatalf("RPC calls = %d, want %d", inv.callCount(), test.calls)
			}
			for i := range test.calls {
				req, ok := inv.callAt(t, i).(*tg.MessagesSearchGlobalRequest)
				if want := int32(min(100, absListingTotal(test.limit))); !ok || req.Q != "query" || req.Limit != want {
					t.Fatalf("call %d = %#v, want a page of %d results", i, inv.callAt(t, i), want)
				}
				switch i {
				case 0:
					if _, ok := req.OffsetPeer.(*tg.InputPeerEmpty); !ok || req.OffsetID != 0 || req.OffsetRate != 0 {
						t.Errorf("first request = %#v, want it to start from the beginning", req)
					}
				case 1:
					// The next page starts right after the last message of the
					// previous one, in every cursor at once.
					peer, ok := req.OffsetPeer.(*tg.InputPeerChannel)
					if !ok || peer.ChannelID != pagedChatID || peer.AccessHash != pagedChatHash || req.OffsetID != 91 || req.OffsetRate != 91 {
						t.Errorf("second request = %#v, want it to continue after message 91 of channel 10", req)
					}
				}
			}
		})
	}
}

func TestSearchGlobal_ChatTypes(t *testing.T) {
	c, inv := newClientWithQueue(t, pagedPage())
	if _, err := c.SearchGlobal(context.Background(), "query", &SearchGlobalOption{UsersOnly: true, GroupsOnly: true}); err != nil {
		t.Fatalf("SearchGlobal() error: %v", err)
	}
	req, ok := inv.lastCall().(*tg.MessagesSearchGlobalRequest)
	if !ok || !req.UsersOnly || !req.GroupsOnly || req.BroadcastsOnly {
		t.Fatalf("request = %#v, want the users and groups flags", inv.lastCall())
	}
}

func TestSearchPosts_Limits(t *testing.T) {
	pages := func() []tg.TLObject {
		return []tg.TLObject{pagedPage(pagedIDs(1, 10)...), pagedPage(pagedIDs(11, 20)...), pagedPage()}
	}
	tests := []struct {
		name  string
		limit int
		want  []int32
		calls int
	}{
		{"zero limit reads everything", 0, pagedIDs(1, 20), 3},
		{"limit one", 1, pagedIDs(1, 1), 1},
		{"limit equal to the page size", 10, pagedIDs(1, 10), 1},
		{"limit over one page", 12, pagedIDs(1, 12), 2},
		{"negative limit counts like its absolute value", -12, pagedIDs(1, 12), 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c, inv := newClientWithQueue(t, pages()...)

			result, err := c.SearchPosts(context.Background(), "", "#tag", 0, 0, 0, test.limit)
			if err != nil {
				t.Fatalf("SearchPosts(limit %d) error: %v", test.limit, err)
			}
			if got := pagedMessageIDs(result.Messages); !slices.Equal(got, test.want) {
				t.Fatalf("post IDs = %v, want %v", got, test.want)
			}
			if inv.callCount() != test.calls {
				t.Fatalf("RPC calls = %d, want %d", inv.callCount(), test.calls)
			}
			for i := range test.calls {
				req, ok := inv.callAt(t, i).(*tg.ChannelsSearchPostsRequest)
				if want := int32(min(100, absListingTotal(test.limit))); !ok || req.Hashtag != "#tag" || req.Limit != want {
					t.Fatalf("call %d = %#v, want a page of %d posts", i, inv.callAt(t, i), want)
				}
				switch i {
				case 0:
					if req.OffsetID != 0 || req.OffsetRate != 0 || req.OffsetPeer != nil {
						t.Errorf("first request = %#v, want it to start from the beginning", req)
					}
				case 1:
					peer, ok := req.OffsetPeer.(*tg.InputPeerChannel)
					if !ok || peer.ChannelID != pagedChatID || req.OffsetID != 10 || req.OffsetRate != 10 {
						t.Errorf("second request = %#v, want it to continue after post 10 of channel 10", req)
					}
				}
			}
			// The result reports the total and where a limited search stopped.
			if result.Count != 1000 {
				t.Errorf("Count = %d, want the count reported by the server", result.Count)
			}
			last := test.want[len(test.want)-1]
			if result.NextOffsetID != last || result.NextOffsetRate != last {
				t.Errorf("next cursor = rate %d id %d, want it to follow post %d", result.NextOffsetRate, result.NextOffsetID, last)
			}
			if peer, ok := result.NextOffsetPeer.(*tg.InputPeerChannel); !ok || peer.ChannelID != pagedChatID {
				t.Errorf("NextOffsetPeer = %#v, want channel 10", result.NextOffsetPeer)
			}
		})
	}
}

func TestStreamWindow(t *testing.T) {
	const chunk = 1 << 20
	tests := []struct {
		name     string
		opts     *params.Download
		fileSize int64
		want     int64
		limit    int
		wantErr  bool
	}{
		{"defaults", nil, 0, 0, allItems, false},
		{"empty options", &params.Download{}, 5 * chunk, 0, allItems, false},
		{"chunk offset", &params.Download{Offset: 2}, 5 * chunk, 2 * chunk, allItems, false},
		{"chunk limit", &params.Download{Limit: 3}, 5 * chunk, 0, 3, false},
		{"negative chunk limit counts like its absolute value", &params.Download{Limit: -3}, 5 * chunk, 0, 3, false},
		{"negative chunk offset counts from the end", &params.Download{Offset: -1}, 5*chunk + 5, 5 * chunk, allItems, false},
		{"negative chunk offset beyond the end", &params.Download{Offset: -9}, 5 * chunk, 4 * chunk, allItems, false},
		{"negative chunk offset without the file size", &params.Download{Offset: -1}, 0, 0, 0, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			offset, limit, err := streamWindow(test.opts, chunk, test.fileSize)
			if test.wantErr {
				if err == nil {
					t.Fatalf("streamWindow() error = nil, want one")
				}
				return
			}
			if err != nil {
				t.Fatalf("streamWindow() error: %v", err)
			}
			if offset != test.want || limit != test.limit {
				t.Fatalf("streamWindow() = offset %d limit %d, want %d and %d", offset, limit, test.want, test.limit)
			}
		})
	}
}

func TestStreamFile_ChunkWindow(t *testing.T) {
	data := make([]byte, int64(downloadChunkSize)*2+500)
	for i := range data {
		data[i] = byte(i)
	}
	location := &tg.InputDocumentFileLocation{ID: 100, AccessHash: 200}
	stream := func(t *testing.T, opts *params.Download) []byte {
		t.Helper()
		ch, err := streamFileRPC(context.Background(), tg.NewRPCClient(newMockDownloadInvoker(data)), location, int64(len(data)), opts)
		if err != nil {
			t.Fatalf("streamFileRPC() error: %v", err)
		}
		var got []byte
		for chunk := range ch {
			if chunk.Err != nil {
				t.Fatalf("chunk error: %v", chunk.Err)
			}
			got = append(got, chunk.Data...)
		}
		return got
	}

	t.Run("whole file", func(t *testing.T) {
		if got := stream(t, nil); !bytes.Equal(got, data) {
			t.Fatalf("streamed %d bytes, want the whole file", len(got))
		}
	})
	t.Run("limit one chunk", func(t *testing.T) {
		if got := stream(t, &params.Download{Limit: 1}); !bytes.Equal(got, data[:downloadChunkSize]) {
			t.Fatalf("streamed %d bytes, want the first chunk", len(got))
		}
	})
	t.Run("offset one chunk", func(t *testing.T) {
		if got := stream(t, &params.Download{Offset: 1}); !bytes.Equal(got, data[downloadChunkSize:]) {
			t.Fatalf("streamed %d bytes, want everything after the first chunk", len(got))
		}
	})
	t.Run("offset and limit", func(t *testing.T) {
		if got := stream(t, &params.Download{Offset: 1, Limit: 1}); !bytes.Equal(got, data[downloadChunkSize:2*downloadChunkSize]) {
			t.Fatalf("streamed %d bytes, want the second chunk only", len(got))
		}
	})
	t.Run("negative offset counts from the end", func(t *testing.T) {
		if got := stream(t, &params.Download{Offset: -1}); !bytes.Equal(got, data[2*downloadChunkSize:]) {
			t.Fatalf("streamed %d bytes, want the last chunk", len(got))
		}
	})
	t.Run("negative offset without the file size", func(t *testing.T) {
		ch, err := streamFileRPC(context.Background(), tg.NewRPCClient(newMockDownloadInvoker(data)), location, 0, &params.Download{Offset: -1})
		if err == nil {
			t.Fatalf("streamFileRPC() error = nil, want one")
		}
		if ch != nil {
			t.Fatalf("streamFileRPC() channel = %v, want none", ch)
		}
	})
}
