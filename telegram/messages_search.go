package telegram

import (
	"context"
	"fmt"

	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// SearchMessages searches for messages within a specific chat matching the given
// query string, fetching as many pages as needed to reach the limit (0 returns
// every match). Supports filtering by sender, date range, message type, and forum
// topic.
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - chatID: the chat to search within
//   - query: the search string; use empty string to match all messages (useful with filters)
//   - opts: optional SearchMessagesOption for the limit, offset, ID and date bounds, sender, and type filters
//
// Returns the matching messages on success.
//
// Returns an error if:
//   - the peer cannot be resolved
//   - the search query is rejected by the server
//   - an RPC call fails
//
// Example:
//
//	ctx := context.Background()
//	msgs, err := client.SearchMessages(ctx, chatID, "hello",
//	    &SearchMessagesOption{Limit: 10},
//	)
//	if err != nil {
//	    log.Fatal(err)
//	}
//	for _, m := range msgs {
//		fmt.Println(m.ID, m.Text)
//	}
func (c *MessageMethods) SearchMessages(ctx context.Context, chatID int64, query string, opts ...*SearchMessagesOption) ([]*types.Message, error) {
	c.Log.Debugf("SearchMessages chat_id=%d", chatID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}

	opt := getOptDef(&SearchMessagesOption{}, opts...)

	total := absListingTotal(opt.Limit)

	filter := opt.Filter
	if filter == nil {
		filter = &tg.InputMessagesFilterEmpty{}
	}

	size := int32(pageLimit(total, chatHistoryPageSize))
	messages := make([]*types.Message, 0)
	for {
		req := &tg.MessagesSearchRequest{
			Peer:      peer,
			Q:         query,
			FromID:    opt.FromID,
			Filter:    filter,
			MinDate:   opt.MinDate,
			MaxDate:   opt.MaxDate,
			OffsetID:  opt.OffsetID,
			AddOffset: int32(opt.Offset) + int32(len(messages)),
			Limit:     size,
			MaxID:     opt.MaxID,
			MinID:     opt.MinID,
		}
		if opt.TopMsgID != nil {
			req.TopMsgID = *opt.TopMsgID
		}
		result, err := c.Raw().MessagesSearch(ctx, req)
		if err != nil {
			return nil, fmt.Errorf("search: %w", err)
		}
		page, err := extractMessagesFromMessagesClass(result, c)
		if err != nil {
			return nil, err
		}
		if len(page) == 0 {
			return messages, nil
		}
		messages = append(messages, page...)
		if len(messages) >= total {
			break
		}
	}
	return trimListing(messages, total), nil
}

// SearchGlobal performs a global search across all of the user's chats for messages
// matching the given query, fetching as many pages as needed to reach the limit (0
// returns every match). Results can be scoped to channels, groups or users only, or
// to a specific chat folder.
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - query: the search string
//   - opts: optional SearchGlobalOption for the limit, starting page, date range, chat type, and folder filters
//
// Returns the matching messages on success.
//
// Returns an error if:
//   - the search query is rejected by the server
//   - an RPC call fails
//
// Example:
//
//	ctx := context.Background()
//	msgs, err := client.SearchGlobal(ctx, "important announcement",
//	    &SearchGlobalOption{Limit: 20},
//	)
//	if err != nil {
//	    log.Fatal(err)
//	}
//	for _, m := range msgs {
//		fmt.Println(m.ID, m.Text)
//	}
func (c *MessageMethods) SearchGlobal(ctx context.Context, query string, opts ...*SearchGlobalOption) ([]*types.Message, error) {
	c.Log.Debug("SearchGlobal")
	opt := getOptDef(&SearchGlobalOption{}, opts...)

	total := absListingTotal(opt.Limit)

	offsetPeer := opt.OffsetPeer
	if offsetPeer == nil {
		offsetPeer = &tg.InputPeerEmpty{}
	}

	filter := opt.Filter
	if filter == nil {
		filter = &tg.InputMessagesFilterEmpty{}
	}

	size := int32(pageLimit(total, chatHistoryPageSize))
	offsetRate, offsetID := opt.OffsetRate, opt.OffsetID
	messages := make([]*types.Message, 0)
	for {
		req := &tg.MessagesSearchGlobalRequest{
			Q:              query,
			Filter:         filter,
			MinDate:        opt.MinDate,
			MaxDate:        opt.MaxDate,
			OffsetRate:     offsetRate,
			OffsetPeer:     offsetPeer,
			OffsetID:       offsetID,
			Limit:          size,
			UsersOnly:      opt.UsersOnly,
			BroadcastsOnly: opt.BroadcastsOnly,
			GroupsOnly:     opt.GroupsOnly,
		}
		if opt.FolderID != nil {
			req.FolderID = *opt.FolderID
		}
		result, err := c.Raw().MessagesSearchGlobal(ctx, req)
		if err != nil {
			return nil, fmt.Errorf("search global: %w", err)
		}
		c.cacheMessagesPeers(result)
		page, err := extractMessagesFromMessagesClass(result, c)
		if err != nil {
			return nil, err
		}
		if len(page) == 0 {
			return messages, nil
		}
		messages = append(messages, page...)
		if len(messages) >= total {
			break
		}
		last := page[len(page)-1]
		if last.Chat == nil {
			break
		}
		// The next page starts right after the last message of this one.
		offsetPeer, err = resolvePeer(ctx, c.Client, last.Chat.ID)
		if err != nil {
			return nil, fmt.Errorf("search global: resolve offset peer: %w", err)
		}
		offsetRate = int32(last.Date.Unix())
		offsetID = last.ID
	}
	return trimListing(messages, total), nil
}

// SearchMessagesCount returns the total number of messages matching the query within
// a specific chat. It performs a minimal search (limit=1) to extract the total count
// from the server response without fetching full message data.
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - chatID: the chat to search within
//   - query: the search string
//
// Returns the total number of matching messages on success.
//
// Returns an error if:
//   - the peer cannot be resolved
//   - the RPC call fails
func (c *MessageMethods) SearchMessagesCount(ctx context.Context, chatID int64, query string) (int32, error) {
	c.Log.Debugf("SearchMessagesCount chat_id=%d", chatID)
	peer, err := resolvePeer(ctx, c.Client, chatID)
	if err != nil {
		return 0, fmt.Errorf("resolve peer: %w", err)
	}

	req := &tg.MessagesSearchRequest{
		Peer:   peer,
		Q:      query,
		Filter: &tg.InputMessagesFilterEmpty{},
		Limit:  1,
	}

	rpc := c.Raw()
	result, err := rpc.MessagesSearch(ctx, req)
	if err != nil {
		return 0, err
	}
	return extractMessagesCount(result)
}

// SearchGlobalCount returns the total number of messages matching the query across
// all of the user's chats. It performs a minimal search (limit=1) to extract the
// total count without fetching full message data.
//
// Parameters:
//   - ctx: context for cancellation and deadlines
//   - query: the search string
//
// Returns the total number of matching messages on success.
//
// Returns an error if:
//   - the RPC call fails
func (c *MessageMethods) SearchGlobalCount(ctx context.Context, query string) (int32, error) {
	c.Log.Debug("SearchGlobalCount")
	req := &tg.MessagesSearchGlobalRequest{
		Q:          query,
		Filter:     &tg.InputMessagesFilterEmpty{},
		Limit:      1,
		OffsetPeer: &tg.InputPeerEmpty{},
	}

	rpc := c.Raw()
	result, err := rpc.MessagesSearchGlobal(ctx, req)
	if err != nil {
		return 0, err
	}
	return extractMessagesCount(result)
}

func extractMessagesCount(result tg.MessagesClass) (int32, error) {
	switch v := result.(type) {
	case *tg.MessagesMessages:
		return int32(len(v.Messages)), nil
	case *tg.MessagesMessagesSlice:
		return v.Count, nil
	case *tg.MessagesChannelMessages:
		return v.Count, nil
	case *tg.MessagesMessagesNotModified:
		return 0, nil
	default:
		return 0, fmt.Errorf("unexpected messages type %T", result)
	}
}
