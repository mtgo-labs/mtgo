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
	if total >= 0 && len(items) > total {
		return items[:total]
	}
	return items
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
