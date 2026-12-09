package telegram

import (
	"math"

	"github.com/mtgo-labs/mtgo/tg"
)

// allItems is the total size of the listings that fetch every result. It is
// the largest count a listing can name, so such a listing only stops when the
// server returns an empty page.
const allItems = math.MaxInt32

// Page limits of the listings that can need more than one request. Each is
// the largest page requested from the servers for that listing.
const (
	chatHistoryPageSize            = 100 // messages.getHistory, getSavedHistory, getReplies and the message searches
	personalChannelHistoryPageSize = 20  // messages.getPersonalChannelHistory
	chatMembersPageSize            = 200 // channels.getParticipants
	topPeersPageSize               = 30  // contacts.getTopPeers
	adminLogPageSize               = 100 // channels.getAdminLog
	chatInvitesPageSize            = 100 // messages.getExportedChatInvites, getChatInviteImporters
	giftsPageSize                  = 100 // the star gift listings
	storiesPageSize                = 100 // stories.getStoriesArchive, getPinnedStories, getStoryViewsList
	myStickersPageSize             = 100 // messages.getMyStickers
	savedMusicPageSize             = 100 // users.getSavedMusic
	userPhotosPageSize             = 100 // photos.getUserPhotos
	dialogsPageSize                = 100 // messages.getDialogs, getSavedDialogs
	forumTopicsPageSize            = 100 // messages.getForumTopics
	blockedPageSize                = 100 // contacts.getBlocked
	contactsSearchPageSize         = 100 // contacts.search
)

// listingTotal converts a limit into the number of items a listing fetches in
// total. A zero limit fetches everything.
func listingTotal(limit int) int {
	if limit == 0 {
		return allItems
	}
	return limit
}

// absListingTotal is listingTotal for the listings that treat a negative limit
// like its absolute value.
func absListingTotal(limit int) int {
	if limit < 0 {
		if limit == math.MinInt {
			return allItems
		}
		limit = -limit
	}
	return listingTotal(limit)
}

// pageLimit is the number of items to request in one page of a listing that
// fetches total items in total, at most max per page.
func pageLimit(total, max int) int {
	return min(max, total)
}

// trimListing cuts the items of a listing down to the number it was asked
// for, when a server returned more of them than the last page requested.
func trimListing[T any](items []T, total int) []T {
	// A negative limit is sent as such; a server that answers with a page
	// anyway ends the listing with its first item.
	if total < 0 {
		total = 1
	}
	if len(items) > total {
		return items[:total]
	}
	return items
}

// storyItemID is the ID of a story item, whatever its kind.
func storyItemID(item tg.StoryItemClass) int32 {
	switch story := item.(type) {
	case *tg.StoryItem:
		return story.ID
	case *tg.StoryItemSkipped:
		return story.ID
	case *tg.StoryItemDeleted:
		return story.ID
	}
	return 0
}

// pageHasChat reports whether a page carries the chat with the raw ID.
func pageHasChat(chats []tg.ChatClass, id int64) bool {
	for _, chat := range chats {
		switch chat := chat.(type) {
		case *tg.Chat:
			if chat.ID == id {
				return true
			}
		case *tg.Channel:
			if chat.ID == id {
				return true
			}
		}
	}
	return false
}

// stickerSetID is the ID of the sticker set a covered sticker set carries.
func stickerSetID(covered tg.StickerSetCoveredClass) int64 {
	var set tg.StickerSetClass
	switch covered := covered.(type) {
	case *tg.StickerSetCovered:
		set = covered.Set
	case *tg.StickerSetMultiCovered:
		set = covered.Set
	case *tg.StickerSetFullCovered:
		set = covered.Set
	case *tg.StickerSetNoCovered:
		set = covered.Set
	}
	if full, ok := set.(*tg.StickerSet); ok {
		return full.ID
	}
	return 0
}

// importerOffsetUser is the user an invite importer listing continues after.
// The page's copy of the user carries its access hash; a user the page only
// mentions, such as a deleted account, is still named by its ID so that the
// listing goes on instead of asking for its first page again.
func importerOffsetUser(users []tg.UserClass, id int64) tg.InputUserClass {
	for _, u := range users {
		switch user := u.(type) {
		case *tg.User:
			if user.ID == id {
				return &tg.InputUser{UserID: user.ID, AccessHash: user.AccessHash}
			}
		case *tg.UserEmpty:
			if user.ID == id {
				return &tg.InputUser{UserID: user.ID}
			}
		}
	}
	return &tg.InputUser{UserID: id}
}

// cacheMessagesPeers caches the users and chats carried by a message listing,
// so that the peers of its messages can be named as offsets of later pages.
func (c *Client) cacheMessagesPeers(result tg.MessagesClass) {
	switch v := result.(type) {
	case *tg.MessagesMessages:
		c.peersManager().Ingest(v.Users, v.Chats)
	case *tg.MessagesMessagesSlice:
		c.peersManager().Ingest(v.Users, v.Chats)
	case *tg.MessagesChannelMessages:
		c.peersManager().Ingest(v.Users, v.Chats)
	}
}
