package telegram

import (
	"context"

	"github.com/mtgo-labs/mtgo/tg"
)

// ChatJoinRequestQueryResult selects the outcome of a chat join request
// query that a bot answers with AnswerChatJoinRequestQuery.
type ChatJoinRequestQueryResult int

// Join-request query outcomes, mirroring Bot API answerChatJoinRequest.
const (
	// ChatJoinRequestApprove approves the request: the user joins the chat.
	ChatJoinRequestApprove ChatJoinRequestQueryResult = iota
	// ChatJoinRequestDecline declines the request.
	ChatJoinRequestDecline
	// ChatJoinRequestQueue leaves the request pending for an administrator.
	ChatJoinRequestQueue
)

func (r ChatJoinRequestQueryResult) result() tg.JoinChatBotResultClass {
	switch r {
	case ChatJoinRequestDecline:
		return &tg.JoinChatBotResultDeclined{}
	case ChatJoinRequestQueue:
		return &tg.JoinChatBotResultQueued{}
	default:
		return &tg.JoinChatBotResultApproved{}
	}
}

// AnswerChatJoinRequestQuery answers a chat join request the user sent by
// clicking the bot's request-chat button.
func (c *BotsMethods) AnswerChatJoinRequestQuery(ctx context.Context, chatJoinRequestQueryID int64, result ChatJoinRequestQueryResult) error {
	c.Log.Debugf("AnswerChatJoinRequestQuery query_id=%d result=%d", chatJoinRequestQueryID, result)
	_, err := c.Raw().BotsSetJoinChatResults(ctx, &tg.BotsSetJoinChatResultsRequest{
		QueryID: chatJoinRequestQueryID,
		Result:  result.result(),
	})
	return err
}

// SendChatJoinRequestWebApp answers a chat join request query by sending the
// user to a Mini App at webAppURL that collects the information the chat
// needs before joining.
func (c *BotsMethods) SendChatJoinRequestWebApp(ctx context.Context, chatJoinRequestQueryID int64, webAppURL string) error {
	c.Log.Debugf("SendChatJoinRequestWebApp query_id=%d", chatJoinRequestQueryID)
	_, err := c.Raw().BotsSetJoinChatResults(ctx, &tg.BotsSetJoinChatResultsRequest{
		QueryID: chatJoinRequestQueryID,
		Result:  &tg.JoinChatBotResultWebView{URL: webAppURL},
	})
	return err
}
