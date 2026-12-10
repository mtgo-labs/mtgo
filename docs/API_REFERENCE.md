# mtgo API Reference

> mtgo (MTProto Go) is a Go Telegram MTProto client library.
> This reference is generated from the source tree by `cmd/apicoverage`; do not edit by hand.

- [Architecture](#architecture)
- [Quick start](#quick-start)
- [Client operations by domain](#client-operations-by-domain)
- [Bound methods by type](#bound-methods-by-type)
- [Option structs](#option-structs)

## Architecture

`telegram.Client` is composed of twenty domain method groups. Every group method is
promoted onto the client itself, so `client.SendMessage` and `client.MessageMethods.SendMessage`
are the same call; a static collision test guarantees no name is ever defined twice.

Updates arrive through handlers (the `telegram.Handler` interface, registered with
`AddHandler`, plus middleware) and carry typed payloads (Message, CallbackQuery, WidgetQuery, …).
Payload types constructed by the client carry a minimal binder interface, so their convenience
methods (Reply, Edit, Answer, …) work without holding a client reference — and every
convenience method has a `NameContext` explicit-context form.

Low-level needs are served by `client.Raw()` (typed raw RPC), `InvokeJSON`, and the
`tg` generated types (TL layer 237). The full generated inventory — including the
deliberately unwrapped TL-function list — lives in [api-coverage.md](api-coverage.md).

## Quick start

```go
client, _ := telegram.NewClient(apiID, "api-hash", &telegram.Config{...})
_ = client.Connect(30 * time.Second)

// Phone-code sign-in.
sent, _ := client.SendPhoneNumberCode(ctx, "+1234567890")
user, err := client.SignIn(ctx, "+1234567890", sent.PhoneCodeHash, "12345")
if errors.Is(err, telegram.Err2FARequired) {
    user, err = client.CheckPassword(ctx, "cloud-password")
}

// Send media and text; optional parameters live in params structs.
msg, _ := client.SendMessage(ctx, chatID, "hello",
    &params.SendMessage{ReplyToMessageID: 42})
client.SendPhoto(ctx, chatID, &telegram.InputFile{Path: "cat.jpg"}, "caption")

// Bound convenience methods.
_ = msg.Reply("right back")
updated, _ := msg.EditWidgetData(`{"v":2}`, "")
```

## Client operations by domain

### Account

account-level settings — `*AccountMethods`

| Operation | Signature | Purpose |
|---|---|---|
| `AcceptTermsOfService` | `AcceptTermsOfService(ctx context.Context, terms *tg.HelpTermsOfService) (error)` | AcceptTermsOfService accepts a pending terms-of-service revision, as returned by GetTermsOfServiceUpdate. |
| `AddProfileAudio` | `AddProfileAudio(ctx context.Context, file *InputFile, opts ...*params.SendAudio) (error)` | AddProfileAudio adds an audio file to the front of the logged-in user's profile audio. |
| `FinishTakeoutSession` | `FinishTakeoutSession(ctx context.Context, success bool) (error)` | FinishTakeoutSession terminates the active takeout session with account.finishTakeoutSession, wrapped in invokeWithTakeout as the API requires. |
| `GetAccountTTL` | `GetAccountTTL(ctx context.Context) (int32, error)` | GetAccountTTL returns the number of days after which the account will self-destruct if the user does not log in. |
| `GetGlobalPrivacySettings` | `GetGlobalPrivacySettings(ctx context.Context) (*tg.GlobalPrivacySettings, error)` | GetGlobalPrivacySettings returns the current global privacy settings for the account. |
| `GetPrivacy` | `GetPrivacy(ctx context.Context, key tg.InputPrivacyKeyClass) ([]tg.PrivacyRuleClass, error)` | GetPrivacy returns the current privacy rules for the given privacy key. |
| `GetTermsOfServiceUpdate` | `GetTermsOfServiceUpdate(ctx context.Context) (*tg.HelpTermsOfService, error)` | GetTermsOfServiceUpdate returns the pending terms-of-service revision the logged-in user has not accepted yet, or nil when the current terms are already accepted. |
| `RemoveProfileAudio` | `RemoveProfileAudio(ctx context.Context, document tg.InputDocumentClass) (error)` | RemoveProfileAudio removes an audio file from the logged-in user's profile. |
| `SetAccountTTL` | `SetAccountTTL(ctx context.Context, days int32) (error)` | SetAccountTTL sets the number of days after which the account will self-destruct if the user does not log in. |
| `SetGlobalPrivacySettings` | `SetGlobalPrivacySettings(ctx context.Context, settings *tg.GlobalPrivacySettings) (error)` | SetGlobalPrivacySettings applies the given global privacy settings to the account. |
| `SetInactiveSessionTTL` | `SetInactiveSessionTTL(ctx context.Context, inactiveSessionTTLDays int32) (error)` | SetInactiveSessionTTL sets the number of days of inactivity after which sessions terminate themselves (1 to 366). |
| `SetPrivacy` | `SetPrivacy(ctx context.Context, key tg.InputPrivacyKeyClass, rules []tg.InputPrivacyRuleClass) (error)` | SetPrivacy sets the privacy rules for the given privacy key. |
| `SetProfileAudioPosition` | `SetProfileAudioPosition(ctx context.Context, document, after tg.InputDocumentClass) (error)` | SetProfileAudioPosition moves an audio file of the logged-in user's profile after another one; a nil after moves it to the front. |
| `StartTakeoutSession` | `StartTakeoutSession(ctx context.Context, opts TakeoutOptions) (*tg.AccountTakeout, error)` | StartTakeoutSession initializes a takeout session for data export and activates it on this client: every subsequent API call, file downloads included, is wrapped in invokeWithTakeout. |
| `TakeoutSessionID` | `TakeoutSessionID() (int64)` | TakeoutSessionID returns the id of the active takeout session, or 0 when no session is active. |

### Advanced

raw RPC escape hatches — `*AdvancedMethods`

| Operation | Signature | Purpose |
|---|---|---|
| `ConnectionSnapshot` | `ConnectionSnapshot() (ConnectionSnapshot)` | ConnectionSnapshot returns transport and connection lifecycle diagnostics. |
| `InvokeJSON` | `InvokeJSON(ctx context.Context, functionName string, payload []byte, useSnakeCase bool) ([]byte, error)` | InvokeJSON sends a raw Telegram API call encoded as JSON. |
| `LoadSnapshot` | `LoadSnapshot() (LoadSnapshot)` | LoadSnapshot returns an aggregated view of the client's internal load state. |
| `RPC` | `RPC() (*tg.RPCClient)` | RPC is an alias for [Client.Raw]. |
| `Raw` | `Raw() (*tg.RPCClient)` | Raw returns a low-level tg.RPCClient that sends TL objects directly to the Telegram server. |

### Auth

authorization — `*AuthMethods`

| Operation | Signature | Purpose |
|---|---|---|
| `ChangePhoneNumber` | `ChangePhoneNumber(ctx context.Context, phoneNumber, phoneCodeHash, phoneCode string) (*types.User, error)` | ChangePhoneNumber completes a phone-number change with the code delivered to the new number and returns the updated user. |
| `CheckPassword` | `CheckPassword(ctx context.Context, password string) (*types.User, error)` | CheckPassword completes authentication for an account that has two-factor authentication (2FA) enabled. |
| `CheckPasswordBytes` | `CheckPasswordBytes(ctx context.Context, password []byte) (*types.User, error)` | CheckPasswordBytes authenticates the account's two-factor authentication password, held in bytes so it never has to become a Go string — pass LockedBuffer.Bytes(). |
| `CheckQRCodeLoginToken` | `CheckQRCodeLoginToken(ctx context.Context, token []byte) (*types.User, error)` | CheckQRCodeLoginToken checks whether the given token has been scanned by an authenticated Telegram client. |
| `GetActiveSessions` | `GetActiveSessions(ctx context.Context) (*ActiveSessions, error)` | GetActiveSessions retrieves all active sessions for the currently authorized account. |
| `GetPasswordHint` | `GetPasswordHint(ctx context.Context) (string, error)` | GetPasswordHint retrieves the optional hint string configured for the account's two-factor authentication password. |
| `GetQRCodeLoginToken` | `GetQRCodeLoginToken(ctx context.Context) (*QRLoginToken, error)` | GetQRCodeLoginToken requests a new QR code login token from Telegram. |
| `RecoverPassword` | `RecoverPassword(ctx context.Context, code string) (*types.User, error)` | RecoverPassword authenticates the user using a recovery code sent to the account's recovery email address. |
| `RequestPasswordRecovery` | `RequestPasswordRecovery(ctx context.Context) (string, error)` | RequestPasswordRecovery asks Telegram to email a recovery code for an account whose cloud password is unknown. |
| `ResendPhoneNumberCode` | `ResendPhoneNumberCode(ctx context.Context, phoneNumber, phoneCodeHash, reason string) (*SendCodeResult, error)` | ResendPhoneNumberCode re-requests the verification code for an ongoing sign-in, typically to deliver it through the next code type (for example from SMS to a phone call). |
| `ResetSession` | `ResetSession(ctx context.Context, hash int64) (error)` | ResetSession terminates a specific session identified by its hash. |
| `ResetSessions` | `ResetSessions(ctx context.Context) (error)` | ResetSessions terminates every other active session of the logged-in user. |
| `SendChangePhoneNumberCode` | `SendChangePhoneNumberCode(ctx context.Context, phoneNumber string) (*SendCodeResult, error)` | SendChangePhoneNumberCode starts a phone-number change by requesting a verification code for the new number. |
| `SendPhoneNumberCode` | `SendPhoneNumberCode(ctx context.Context, phoneNumber string) (*SendCodeResult, error)` | SendPhoneNumberCode requests Telegram to send a verification code to the given phone number. |
| `SignIn` | `SignIn(ctx context.Context, phoneNumber, phoneCodeHash, phoneCode string) (*types.User, error)` | SignIn authenticates a user with the phone number, verification code, and the phone code hash returned by SendPhoneNumberCode. |
| `SignOut` | `SignOut(ctx context.Context) (bool, error)` | SignOut logs the current session out of Telegram and disconnects the client from the server. |
| `SignUp` | `SignUp(ctx context.Context, phoneNumber, phoneCodeHash, firstName string, lastName ...string) (*types.User, error)` | SignUp registers a new Telegram account for a phone number that is not yet associated with any account. |

### Bots

bot surface — `*BotsMethods`

| Operation | Signature | Purpose |
|---|---|---|
| `AllowBotToMessage` | `AllowBotToMessage(ctx context.Context, botID int64) (error)` | AllowBotToMessage grants the given business bot permission to message the logged-in user. |
| `AnswerCallbackQuery` | `AnswerCallbackQuery(ctx context.Context, callbackQueryID int64, text string, showAlert bool, url string, cacheTime int) (error)` | AnswerCallbackQuery sends an answer to a callback query originated from an inline button press. |
| `AnswerChatJoinRequestQuery` | `AnswerChatJoinRequestQuery(ctx context.Context, chatJoinRequestQueryID int64, result ChatJoinRequestQueryResult) (error)` | AnswerChatJoinRequestQuery answers a chat join request the user sent by clicking the bot's request-chat button. |
| `AnswerGuestQuery` | `AnswerGuestQuery(ctx context.Context, guestQueryID string, result tg.InputBotInlineResultClass) (*types.SentGuestMessage, error)` | AnswerGuestQuery sends an inline result as a reply to a received guest message. |
| `AnswerInlineQuery` | `AnswerInlineQuery(ctx context.Context, queryID int64, results []tg.InputBotInlineResultClass, opts ...*AnswerInlineQueryOption) (error)` | AnswerInlineQuery sends results for an inline query originated from the @bot search box. |
| `AnswerWebAppQuery` | `AnswerWebAppQuery(ctx context.Context, queryID string, result tg.InputBotInlineResultClass) (*tg.WebViewMessageSent, error)` | AnswerWebAppQuery sends the result of an interaction with a Web App to the Telegram server. |
| `AnswerWidgetQuery` | `AnswerWidgetQuery(ctx context.Context, queryID int64, result string) (error)` | AnswerWidgetQuery answers a widget query issued by a widget message of the logged-in bot. |
| `CanMessageBot` | `CanMessageBot(ctx context.Context, botID int64) (bool, error)` | CanMessageBot reports whether the logged-in user may message the given business bot. |
| `CheckBotUsername` | `CheckBotUsername(ctx context.Context, username string, additional bool) (bool, error)` | CheckBotUsername reports whether a username is free to be assigned to a bot. |
| `CreateBot` | `CreateBot(ctx context.Context, managerBotUserID int64, name, username string, viaLink bool) (*types.User, error)` | CreateBot creates a bot managed by the logged-in user's manager bot and returns the new bot. |
| `DeleteBotCommands` | `DeleteBotCommands(ctx context.Context, scope tg.BotCommandScopeClass, langCode string) (error)` | DeleteBotCommands resets (deletes) all bot commands for the given scope and language code. |
| `DeleteEphemeralMessage` | `DeleteEphemeralMessage(ctx context.Context, chatID int64, receiverUserID int64, ephemeralMessageID int32) (bool, error)` | DeleteEphemeralMessage deletes an ephemeral message the logged-in bot sent to a user. |
| `EditBotProfileWidgetChatData` | `EditBotProfileWidgetChatData(ctx context.Context, userID int64, chatData string) (error)` | EditBotProfileWidgetChatData updates the logged-in bot's profile widget data for one user. |
| `EditBotProfileWidgetData` | `EditBotProfileWidgetData(ctx context.Context, publicData string, cacheTime int32) (error)` | EditBotProfileWidgetData updates the public data of the logged-in bot's profile widget. |
| `EditEphemeralMessageCaption` | `EditEphemeralMessageCaption(ctx context.Context, chatID int64, receiverUserID int64, ephemeralMessageID int32, caption string, opts ...*params.EditMessage) (*types.Message, error)` | EditEphemeralMessageCaption edits the caption of an ephemeral media message the logged-in bot sent to a user and returns the edited message. |
| `EditEphemeralMessageMedia` | `EditEphemeralMessageMedia(ctx context.Context, chatID int64, receiverUserID int64, ephemeralMessageID int32, media tg.InputMediaClass, opts ...*params.EditMessage) (*types.Message, error)` | EditEphemeralMessageMedia replaces the media of an ephemeral message the logged-in bot sent to a user; the caption comes from the options, and the edited message is returned. |
| `EditEphemeralMessageReplyMarkup` | `EditEphemeralMessageReplyMarkup(ctx context.Context, chatID int64, receiverUserID int64, ephemeralMessageID int32, replyMarkup tg.ReplyMarkupClass) (*types.Message, error)` | EditEphemeralMessageReplyMarkup changes only the reply markup of an ephemeral message the logged-in bot sent to a user and returns the edited message. |
| `EditEphemeralMessageText` | `EditEphemeralMessageText(ctx context.Context, chatID int64, receiverUserID int64, ephemeralMessageID int32, text string, opts ...*params.EditMessage) (*types.Message, error)` | EditEphemeralMessageText edits the text of an ephemeral message the logged-in bot sent to a user and returns the edited message. |
| `GetBotCommands` | `GetBotCommands(ctx context.Context, langCode string) ([]*tg.BotCommand, error)` | GetBotCommands retrieves the current list of bot commands for the specified language code. |
| `GetBotInfoDescription` | `GetBotInfoDescription(ctx context.Context, langCode string) (string, error)` | GetBotInfoDescription retrieves the bot's long description text for the specified language code. |
| `GetBotInfoShortDescription` | `GetBotInfoShortDescription(ctx context.Context, langCode string) (string, error)` | GetBotInfoShortDescription retrieves the bot's short "about" text for the specified language code. |
| `GetBotName` | `GetBotName(ctx context.Context, langCode string) (string, error)` | GetBotName retrieves the bot's display name for the specified language code. |
| `GetBotProfileWidgetPublicData` | `GetBotProfileWidgetPublicData(ctx context.Context, botUserID int64, hash int64) (*WidgetPublicData, error)` | GetBotProfileWidgetPublicData fetches the public data of a bot's profile widget; call it while the widget is visible and has requested polling. |
| `GetBotProfileWidgetQueryAnswer` | `GetBotProfileWidgetQueryAnswer(ctx context.Context, botUserID int64, queryType tg.WidgetQueryTypeClass, data []byte) (string, error)` | GetBotProfileWidgetQueryAnswer sends a profile widget query to a bot and returns its answer; an empty string when the bot returned no data. |
| `GetBotRecommendations` | `GetBotRecommendations(ctx context.Context, botID int64) ([]*types.User, error)` | GetBotRecommendations returns bots recommended alongside the given bot. |
| `GetBotUserMenuButton` | `GetBotUserMenuButton(ctx context.Context, userID int64) (tg.BotMenuButtonClass, error)` | GetBotUserMenuButton returns the menu button a specific user sees for the logged-in bot. |
| `GetChatMenuButton` | `GetChatMenuButton(ctx context.Context, userID int64) (tg.BotMenuButtonClass, error)` | GetChatMenuButton returns the current menu button configured for the specified user. |
| `GetGameHighScores` | `GetGameHighScores(ctx context.Context, chatID int64, messageID int64, userID int64) ([]*tg.HighScore, error)` | GetGameHighScores returns the high score table for a game message. |
| `GetInlineBotResults` | `GetInlineBotResults(ctx context.Context, bot int64, chatID int64, query, offset string) (*tg.MessagesBotResults, error)` | GetInlineBotResults requests inline results from a bot for the given query. |
| `GetManagedBotAccessSettings` | `GetManagedBotAccessSettings(ctx context.Context, botUserID int64) (*types.BotAccessSettings, error)` | GetManagedBotAccessSettings returns who may use a managed bot. |
| `GetManagedBotToken` | `GetManagedBotToken(ctx context.Context, botUserID int64) (string, error)` | GetManagedBotToken returns the API token of a managed bot. |
| `GetOwnedBots` | `GetOwnedBots(ctx context.Context) ([]*types.User, error)` | GetOwnedBots lists the bots created by the logged-in user. |
| `GetPopularAppBots` | `GetPopularAppBots(ctx context.Context, offset string, limit int) ([]*types.User, string, error)` | GetPopularAppBots searches popular mini-app bots by query. |
| `InvokeWebViewCustomMethod` | `InvokeWebViewCustomMethod(ctx context.Context, botID int64, method, params string) (string, error)` | InvokeWebViewCustomMethod invokes a custom mini-app method on behalf of the logged-in mini app with the given bot. |
| `ReorderBotUsernames` | `ReorderBotUsernames(ctx context.Context, botID int64, order []string) (error)` | ReorderBotUsernames changes the display order of an owned bot's active usernames. |
| `ReplaceManagedBotToken` | `ReplaceManagedBotToken(ctx context.Context, botUserID int64) (string, error)` | ReplaceManagedBotToken revokes the API token of a managed bot and returns the new one. |
| `RequestCallbackAnswer` | `RequestCallbackAnswer(ctx context.Context, chatID int64, messageID int64, data []byte) (*tg.MessagesBotCallbackAnswer, error)` | RequestCallbackAnswer requests the bot's callback answer for a message in a chat. |
| `SendChatJoinRequestWebApp` | `SendChatJoinRequestWebApp(ctx context.Context, chatJoinRequestQueryID int64, webAppURL string) (error)` | SendChatJoinRequestWebApp answers a chat join request query by sending the user to a Mini App at webAppURL that collects the information the chat needs before joining. |
| `SendInlineBotResult` | `SendInlineBotResult(ctx context.Context, chatID int64, queryID int64, resultID string, opts ...*SendInlineBotResultOption) (*types.Message, error)` | SendInlineBotResult sends a specific inline bot result to a chat. |
| `SetBotCommands` | `SetBotCommands(ctx context.Context, scope tg.BotCommandScopeClass, langCode string, commands []*tg.BotCommand) (error)` | SetBotCommands sets the list of bot commands for the given scope and language code. |
| `SetBotDefaultAdminRights` | `SetBotDefaultAdminRights(ctx context.Context, forChannels bool, rights *tg.ChatAdminRights) (error)` | SetBotDefaultAdminRights sets the default administrator rights the logged-in bot requests when added to channels (forChannels true) or groups. |
| `SetBotInfoDescription` | `SetBotInfoDescription(ctx context.Context, langCode, description string) (error)` | SetBotInfoDescription sets the bot's long description text for the specified language code. |
| `SetBotInfoShortDescription` | `SetBotInfoShortDescription(ctx context.Context, langCode, description string) (error)` | SetBotInfoShortDescription sets the bot's short "about" text for the specified language code. |
| `SetBotName` | `SetBotName(ctx context.Context, langCode, name string) (error)` | SetBotName sets the bot's display name for the specified language code. |
| `SetBotUserMenuButton` | `SetBotUserMenuButton(ctx context.Context, userID int64, button tg.BotMenuButtonClass) (error)` | SetBotUserMenuButton sets the menu button a specific user sees for the logged-in bot. |
| `SetChatMenuButton` | `SetChatMenuButton(ctx context.Context, userID int64, button tg.BotMenuButtonClass) (error)` | SetChatMenuButton sets the menu button for the specified user in the bot's chat. |
| `SetGameScore` | `SetGameScore(ctx context.Context, chatID int64, messageID int64, userID int64, score int, force bool) (*types.Message, error)` | SetGameScore sets the game score for the specified user in a game message. |
| `SetInlineGameScore` | `SetInlineGameScore(ctx context.Context, inlineMessageID tg.InputBotInlineMessageIDClass, userID int64, score int, force, editMessage bool) (error)` | SetInlineGameScore sets the game score for a user in a game message sent through the inline mode of the logged-in bot. |
| `SetManagedBotAccessSettings` | `SetManagedBotAccessSettings(ctx context.Context, botUserID int64, isAccessRestricted bool, addedUserIDs []int64) (error)` | SetManagedBotAccessSettings restricts or opens a managed bot. |
| `ToggleBotUsername` | `ToggleBotUsername(ctx context.Context, botID int64, username string, active bool) (error)` | ToggleBotUsername activates or deactivates one of an owned bot's usernames. |
| `UpdateStarRefProgram` | `UpdateStarRefProgram(ctx context.Context, botID int64, commissionPermille int32, durationMonths int32) (*tg.StarRefProgram, error)` | UpdateStarRefProgram configures a bot's affiliate program: the commission (in thousandths) affiliates earn and, optionally, how many months the commission keeps accruing. |

### Business

business profile and links — `*BusinessMethods`

| Operation | Signature | Purpose |
|---|---|---|
| `CreateBusinessChatLink` | `CreateBusinessChatLink(ctx context.Context, link *tg.InputBusinessChatLink) (*tg.BusinessChatLink, error)` | CreateBusinessChatLink creates a new chat link for the logged-in business account from the given link definition. |
| `DeleteBusinessChatLink` | `DeleteBusinessChatLink(ctx context.Context, slug string) (error)` | DeleteBusinessChatLink deletes a business chat link by its slug. |
| `DeleteBusinessMessages` | `DeleteBusinessMessages(ctx context.Context, connectionID string, messageIDs []int32) (int, error)` | DeleteBusinessMessages deletes messages in the chat of a business connection on the business user's behalf and returns how many were deleted. |
| `EditBusinessChatLink` | `EditBusinessChatLink(ctx context.Context, slug string, link *tg.InputBusinessChatLink) (*tg.BusinessChatLink, error)` | EditBusinessChatLink replaces the definition of an existing business chat link, identified by its slug. |
| `GetBusinessAccountGifts` | `GetBusinessAccountGifts(ctx context.Context, connectionID string, opts ...*params.GetGifts) ([]*types.Gift, string, error)` | GetBusinessAccountGifts returns the gifts a business account received and kept, fetching as many pages as needed to reach the limit of opts (0 returns every gift). |
| `GetBusinessAccountStarBalance` | `GetBusinessAccountStarBalance(ctx context.Context, connectionID string) (int64, error)` | GetBusinessAccountStarBalance returns the Stars balance of the user behind a business connection. |
| `GetBusinessChatLinks` | `GetBusinessChatLinks(ctx context.Context) ([]*tg.BusinessChatLink, error)` | GetBusinessChatLinks lists the chat links configured for the logged-in business account. |
| `GetBusinessConnection` | `GetBusinessConnection(ctx context.Context, connectionID string) (*tg.BotBusinessConnection, error)` | GetBusinessConnection retrieves a business connection by its ID. |
| `ResolveBusinessChatLink` | `ResolveBusinessChatLink(ctx context.Context, slug string) (*tg.AccountResolvedBusinessChatLinks, error)` | ResolveBusinessChatLink resolves a business chat link slug and returns the destination peer and greeting message. |
| `SetBusinessAwayMessage` | `SetBusinessAwayMessage(ctx context.Context, message *tg.InputBusinessAwayMessage) (error)` | SetBusinessAwayMessage sets the automated away message sent while the business account is closed. |
| `SetBusinessGreetingMessage` | `SetBusinessGreetingMessage(ctx context.Context, message *tg.InputBusinessGreetingMessage) (error)` | SetBusinessGreetingMessage sets the automated greeting message sent to new business chats. |
| `SetBusinessIntro` | `SetBusinessIntro(ctx context.Context, intro *tg.InputBusinessIntro) (error)` | SetBusinessIntro sets the intro new customers see when opening the business chat. |
| `SetBusinessLocation` | `SetBusinessLocation(ctx context.Context, address string, lat, lng float64) (error)` | SetBusinessLocation sets the business location shown on the logged-in user's profile. |
| `SetBusinessWorkHours` | `SetBusinessWorkHours(ctx context.Context, hours *tg.BusinessWorkHours) (error)` | SetBusinessWorkHours sets the logged-in user's business opening hours shown on their profile. |
| `TransferBusinessAccountStars` | `TransferBusinessAccountStars(ctx context.Context, connectionID string, starCount int64) (error)` | TransferBusinessAccountStars transfers starCount Stars from the user behind a business connection to the logged-in bot. |

### Chat

chat and channel management — `*ChatMethods`

| Operation | Signature | Purpose |
|---|---|---|
| `AddChatMember` | `AddChatMember(ctx context.Context, chatID int64, userID int64) (error)` | AddChatMember adds a user to a channel or supergroup. |
| `AddChatMembers` | `AddChatMembers(ctx context.Context, chatID int64, userIDs []int64, forwardLimit int) ([]*types.FailedToAddMember, error)` | AddChatMembers adds users to a group, supergroup, or channel and returns the users who could not be added. |
| `ArchiveChat` | `ArchiveChat(ctx context.Context, chatID int64) (error)` | ArchiveChat moves the specified chat to the archived chats folder (folder ID 1). |
| `BanChatMember` | `BanChatMember(ctx context.Context, chatID int64, userID int64) (error)` | BanChatMember bans a user from a channel or supergroup, revoking all standard permissions (view messages, send media, embed links, etc.). |
| `CloseForumTopic` | `CloseForumTopic(ctx context.Context, chatID int64, topicID int32) (error)` |  |
| `CreateChannel` | `CreateChannel(ctx context.Context, title, about string, megagroup bool) (*types.Chat, error)` | CreateChannel creates a new channel or megagroup (supergroup). |
| `CreateForumTopic` | `CreateForumTopic(ctx context.Context, chatID int64, title string, iconColor *int32, iconEmojiID *int64) (*types.ForumTopic, error)` |  |
| `CreateGroup` | `CreateGroup(ctx context.Context, title string, userIDs []int64) (*types.Chat, error)` | CreateGroup creates a new basic group chat with the specified title and initial members. |
| `CreateSupergroup` | `CreateSupergroup(ctx context.Context, title, about string) (*types.Chat, error)` | CreateSupergroup creates a new supergroup (megagroup) with the given title and description. |
| `DeleteAllMessageReactions` | `DeleteAllMessageReactions(ctx context.Context, chatID int64, userID int64, actorChatID int64) (error)` | DeleteAllMessageReactions deletes every reaction a participant left on any message of a chat. |
| `DeleteChat` | `DeleteChat(ctx context.Context, chatID int64) (error)` | DeleteChat deletes the specified chat or channel. |
| `DeleteChatPhoto` | `DeleteChatPhoto(ctx context.Context, chatID int64) (error)` | DeleteChatPhoto removes the photo from a chat or channel by setting it to empty. |
| `DeleteForumTopic` | `DeleteForumTopic(ctx context.Context, chatID int64, topicID int32) (error)` |  |
| `DeleteMessageReaction` | `DeleteMessageReaction(ctx context.Context, chatID int64, messageID int32, userID int64, actorChatID int64) (error)` | DeleteMessageReaction deletes the reaction a participant left on one message of a chat. |
| `DeleteUserHistory` | `DeleteUserHistory(ctx context.Context, chatID int64, userID int64) (bool, error)` | DeleteUserHistory deletes every message a user has sent in a channel or supergroup. |
| `EditForumTopic` | `EditForumTopic(ctx context.Context, chatID int64, topicID int32, title *string, iconEmojiID *int64) (error)` |  |
| `GetChat` | `GetChat(ctx context.Context, chatID int64) (*types.Chat, error)` | GetChat retrieves full information about a chat or channel. |
| `GetChatEventLog` | `GetChatEventLog(ctx context.Context, chatID int64, query string, limit int, opts ...*params.GetChatEventLog) ([]*types.ChatEvent, error)` | GetChatEventLog retrieves the administrative log of a channel or supergroup, newest event first, fetching as many pages as needed to reach the limit (0 returns the whole log). |
| `GetChatMember` | `GetChatMember(ctx context.Context, chatID int64, userID int64) (*types.ChatMember, error)` | GetChatMember retrieves information about a single participant in a channel or supergroup. |
| `GetChatMembers` | `GetChatMembers(ctx context.Context, chatID int64, limit int, offset int, opts ...*params.GetChatMembers) ([]*types.ChatMember, error)` | GetChatMembers retrieves the members of a chat, fetching as many pages as needed to reach the limit (0 returns every member). |
| `GetChatMembersCount` | `GetChatMembersCount(ctx context.Context, chatID int64) (int, error)` | GetChatMembersCount returns the total number of participants in a channel or supergroup. |
| `GetChatNotificationSettings` | `GetChatNotificationSettings(ctx context.Context, chatID int64) (*tg.PeerNotifySettings, error)` | GetChatNotificationSettings returns the current notification settings of a chat. |
| `GetChatOnlineCount` | `GetChatOnlineCount(ctx context.Context, chatID int64) (int, error)` |  |
| `GetChatSettings` | `GetChatSettings(ctx context.Context, chatID int64) (*types.ChatSettings, error)` | GetChatSettings returns the settings and metadata of a peer: what the caller may do with it (report, block, add to contacts, invite members) and public profile details such as the registration month. |
| `GetChatShareThemeBackdrops` | `GetChatShareThemeBackdrops(ctx context.Context) ([]*tg.ShareThemeBackdropOption, error)` | GetChatShareThemeBackdrops lists the backdrop options available for shared chat themes. |
| `GetChatShareThemeBackdropsTyped` | `GetChatShareThemeBackdropsTyped(ctx context.Context) ([]*types.ChatShareThemeBackdrop, error)` | GetChatShareThemeBackdropsTyped is [ChatMethods.GetChatShareThemeBackdrops] answering with [types.ChatShareThemeBackdrop] values, the backdrops a [types.ChatShareTheme] names by its BackgroundBackdropID. |
| `GetDialogsCount` | `GetDialogsCount(ctx context.Context, pinnedOnly bool, fromArchive *bool) (int, error)` | GetDialogsCount returns the number of dialogs of the logged-in user. |
| `GetDirectMessagesTopics` | `GetDirectMessagesTopics(ctx context.Context, chatID int64, limit int, excludePinned bool) ([]*types.DirectMessagesTopic, error)` | GetDirectMessagesTopics returns the topics of a channel's direct-messages group, newest first, fetching as many pages as needed to reach the limit (0 returns every topic). |
| `GetDirectMessagesTopicsByID` | `GetDirectMessagesTopicsByID(ctx context.Context, chatID int64, topicIDs []int64) ([]*types.DirectMessagesTopic, error)` | GetDirectMessagesTopicsByID returns the topics of a channel's direct-messages group with the given user IDs. |
| `GetForumTopics` | `GetForumTopics(ctx context.Context, chatID int64, query string, limit int, offsetDate int32, offsetTopic int32, opts ...*params.GetForumTopics) ([]*types.ForumTopic, error)` | GetForumTopics returns the topics of a forum, newest first, fetching as many pages as needed to reach the limit (0 returns every topic). |
| `GetForumTopicsByID` | `GetForumTopicsByID(ctx context.Context, chatID int64, topicIDs []int32) ([]*types.ForumTopic, error)` | GetForumTopicsByID returns the forum topics with the given topic IDs. |
| `GetFullChannel` | `GetFullChannel(ctx context.Context, chatID int64) (*types.Chat, error)` |  |
| `GetPersonalChannels` | `GetPersonalChannels(ctx context.Context) ([]*types.Chat, error)` | GetPersonalChannels lists the channels the logged-in user administrates that can be attached to their profile as a personal channel. |
| `GetSendAsChats` | `GetSendAsChats(ctx context.Context, chatID int64) ([]*types.Chat, error)` |  |
| `GetSimilarChannels` | `GetSimilarChannels(ctx context.Context, chatID int64) ([]*types.Chat, error)` | GetSimilarChannels returns channels similar to the given channel. |
| `GetSuitableDiscussionChats` | `GetSuitableDiscussionChats(ctx context.Context) ([]*types.Chat, error)` |  |
| `GetTopChats` | `GetTopChats(ctx context.Context, category TopChatCategory, limit int) ([]*types.Chat, error)` | GetTopChats returns the most frequently contacted chats in a category, ordered by interaction frequency, fetching as many pages as needed to reach the limit (0 returns all of them). |
| `HideGeneralForumTopic` | `HideGeneralForumTopic(ctx context.Context, chatID int64) (error)` | HideGeneralForumTopic hides the "General" topic of a forum. |
| `JoinChat` | `JoinChat(ctx context.Context, link string) (*types.Chat, error)` | JoinChat joins a chat or channel using a username, invite link, or invite hash. |
| `LeaveChat` | `LeaveChat(ctx context.Context, chatID int64) (error)` | LeaveChat leaves the specified chat or channel. |
| `MarkChatUnread` | `MarkChatUnread(ctx context.Context, chatID int64, unread bool) (error)` | MarkChatUnread toggles the unread status of a chat in the current user's chat list. |
| `MuteChat` | `MuteChat(ctx context.Context, chatID int64) (error)` | MuteChat disables all notifications for the specified chat indefinitely. |
| `PinForumTopic` | `PinForumTopic(ctx context.Context, chatID int64, topicID int32) (error)` | PinForumTopic pins a forum topic so it stays at the top of the topic list. |
| `ProcessChatHasProtectedContentDisableRequest` | `ProcessChatHasProtectedContentDisableRequest(ctx context.Context, chatID int64, requestMessageID int32, approve bool) (error)` | ProcessChatHasProtectedContentDisableRequest approves or declines a user's request, sent as requestMessageID, to lift the content protection of a chat: approve disables the protection, declining keeps it. |
| `PromoteChatMember` | `PromoteChatMember(ctx context.Context, chatID int64, userID int64, adminRights *tg.ChatAdminRights) (error)` | PromoteChatMember promotes a user to administrator in a channel with the specified admin rights. |
| `ReopenForumTopic` | `ReopenForumTopic(ctx context.Context, chatID int64, topicID int32) (error)` |  |
| `ReorderChatUsernames` | `ReorderChatUsernames(ctx context.Context, chatID int64, order []string) (error)` | ReorderChatUsernames changes the display order of a channel's active usernames. |
| `RestrictChatMember` | `RestrictChatMember(ctx context.Context, chatID int64, userID int64, bannedRights *tg.ChatBannedRights) (error)` | RestrictChatMember applies the given banned rights to a user in a channel or supergroup. |
| `SetAdministratorTitle` | `SetAdministratorTitle(ctx context.Context, chatID int64, userID int64, title string) (error)` | SetAdministratorTitle sets the custom administrator title (rank) displayed next to a user's name in a channel or supergroup. |
| `SetChatAccentColor` | `SetChatAccentColor(ctx context.Context, chatID int64, color int32, backgroundEmojiID int64, forProfile bool) (error)` | SetChatAccentColor sets the accent color palette index and background emoji of a channel, or of the logged-in user when chatID is 0. |
| `SetChatDescription` | `SetChatDescription(ctx context.Context, chatID int64, about string) (error)` | SetChatDescription sets the description (about text) of a chat or channel. |
| `SetChatDirectMessagesGroup` | `SetChatDirectMessagesGroup(ctx context.Context, chatID int64, paidMessageStarCount int64, isEnabled *bool) (error)` | SetChatDirectMessagesGroup configures the direct-messages group of a channel: paidMessageStarCount is the number of Stars non-administrators pay per message there (0 for free), and isEnabled opens or closes the group. |
| `SetChatDiscussionGroup` | `SetChatDiscussionGroup(ctx context.Context, broadcastChatID int64, groupChatID int64) (error)` |  |
| `SetChatEmojiStatus` | `SetChatEmojiStatus(ctx context.Context, chatID int64, customEmojiID int64) (error)` | SetChatEmojiStatus sets the custom emoji displayed next to a channel's title. |
| `SetChatMemberTag` | `SetChatMemberTag(ctx context.Context, chatID int64, userID int64, tag string) (error)` | SetChatMemberTag sets the tag shown next to a regular member's name in a group or supergroup; an empty tag removes it. |
| `SetChatNotificationSettings` | `SetChatNotificationSettings(ctx context.Context, chatID int64, settings *tg.InputPeerNotifySettings) (error)` | SetChatNotificationSettings replaces the notification settings of a chat. |
| `SetChatPermissions` | `SetChatPermissions(ctx context.Context, chatID int64, permissions *tg.ChatBannedRights) (error)` | SetChatPermissions sets the default banned rights for all members of a chat or channel. |
| `SetChatPhoto` | `SetChatPhoto(ctx context.Context, chatID int64, photo tg.InputChatPhotoClass) (error)` | SetChatPhoto sets or updates the photo for a chat or channel. |
| `SetChatProtectedContent` | `SetChatProtectedContent(ctx context.Context, chatID int64, enabled bool) (error)` | SetChatProtectedContent enables or disables content protection (no forwarding and no screenshotting of messages) for any chat, group, or channel. |
| `SetChatTTL` | `SetChatTTL(ctx context.Context, chatID int64, ttl int) (error)` | SetChatTTL sets the Time-To-Live (auto-delete) period for messages in a chat. |
| `SetChatTitle` | `SetChatTitle(ctx context.Context, chatID int64, title string) (error)` | SetChatTitle sets the title of a chat or channel. |
| `SetChatUsername` | `SetChatUsername(ctx context.Context, chatID int64, username string) (error)` | SetChatUsername sets the public username of a channel. |
| `SetMainProfileTab` | `SetMainProfileTab(ctx context.Context, chatID int64, tab tg.ProfileTabClass) (error)` | SetMainProfileTab selects the tab a profile opens on. |
| `SetProtectedContent` | `SetProtectedContent(ctx context.Context, chatID int64, enabled bool) (error)` | SetProtectedContent toggles the "protected content" flag on a channel or supergroup. |
| `SetSendAsChat` | `SetSendAsChat(ctx context.Context, chatID int64, sendAs int64) (error)` |  |
| `SetSlowMode` | `SetSlowMode(ctx context.Context, chatID int64, seconds int) (error)` | SetSlowMode configures the slow mode delay for a channel or supergroup. |
| `ToggleForumTopics` | `ToggleForumTopics(ctx context.Context, chatID int64, enabled bool, hasTabs bool, hasSidebar bool) (error)` | ToggleForumTopics enables or disables the forum (topics) layout of a supergroup. |
| `ToggleJoinToSend` | `ToggleJoinToSend(ctx context.Context, chatID int64, enabled bool) (error)` | ToggleJoinToSend enables or disables guest users' ability to send messages in a supergroup without joining it. |
| `TransferChatOwnership` | `TransferChatOwnership(ctx context.Context, chatID int64, userID int64, password string) (error)` |  |
| `UnarchiveChat` | `UnarchiveChat(ctx context.Context, chatID int64) (error)` | UnarchiveChat moves the specified chat from the archived folder back to the main chat list (folder ID 0). |
| `UnbanChatMember` | `UnbanChatMember(ctx context.Context, chatID int64, userID int64) (error)` | UnbanChatMember removes all previously applied ban restrictions from a user in a channel or supergroup, restoring their default permissions. |
| `UnhideGeneralForumTopic` | `UnhideGeneralForumTopic(ctx context.Context, chatID int64) (error)` | UnhideGeneralForumTopic shows the "General" topic of a forum again. |
| `UnmuteChat` | `UnmuteChat(ctx context.Context, chatID int64) (error)` | UnmuteChat re-enables notifications for the specified chat by setting the mute-until value to 0 (no mute). |
| `UnpinAllForumTopicMessages` | `UnpinAllForumTopicMessages(ctx context.Context, chatID int64, topicID int32) (error)` | UnpinAllForumTopicMessages unpins every pinned message of a forum topic. |
| `UnpinAllGeneralForumTopicMessages` | `UnpinAllGeneralForumTopicMessages(ctx context.Context, chatID int64) (error)` | UnpinAllGeneralForumTopicMessages unpins every pinned message of the "General" topic of a forum. |
| `UnpinForumTopic` | `UnpinForumTopic(ctx context.Context, chatID int64, topicID int32) (error)` | UnpinForumTopic unpins a previously pinned forum topic. |

### Contacts

contact book — `*ContactsMethods`

| Operation | Signature | Purpose |
|---|---|---|
| `AddContact` | `AddContact(ctx context.Context, userID int64, firstName, lastName, phone string, share bool) (error)` | AddContact adds a user to the contact list using the provided first name, last name, and phone number. |
| `DeleteContacts` | `DeleteContacts(ctx context.Context, userIDs []int64) (error)` | DeleteContacts removes the specified users from the contact list. |
| `GetContacts` | `GetContacts(ctx context.Context, hash int64) (tg.ContactsClass, error)` | GetContacts retrieves the current user's contact list. |
| `GetContactsCount` | `GetContactsCount(ctx context.Context) (int32, error)` | GetContactsCount returns how many contacts the logged-in user has saved. |
| `ImportContacts` | `ImportContacts(ctx context.Context, contacts []*tg.InputPhoneContact) (*tg.ContactsImportedContacts, error)` | ImportContacts adds phone contacts to the logged-in user's contact list and returns which of them were imported, which are on Telegram, and which the server asked to retry. |
| `SearchContacts` | `SearchContacts(ctx context.Context, query string, limit int) (*SearchResult, error)` | SearchContacts searches the user's Telegram contacts and global user database for the given query string. |
| `SetContactNote` | `SetContactNote(ctx context.Context, userID int64, note string) (error)` | SetContactNote attaches a short private note to a contact, visible only to the logged-in user. |

### Feed

newsfeed — `*FeedMethods`

| Operation | Signature | Purpose |
|---|---|---|
| `ClickNewsfeedSponsoredMessage` | `ClickNewsfeedSponsoredMessage(ctx context.Context, messageID []byte, isMediaClick, fromFullscreen bool) (error)` | ClickNewsfeedSponsoredMessage records that the user opened the advertised chat through a sponsored newsfeed message. |
| `GetNewsfeed` | `GetNewsfeed(ctx context.Context, opts ...*NewsfeedOption) ([]*types.Message, error)` | GetNewsfeed returns channel posts from the newsfeed in reverse chronological order, fetching as many pages as needed to reach Limit. |
| `GetNewsfeedHiddenChannels` | `GetNewsfeedHiddenChannels(ctx context.Context, q, offset string, limit int) (*NewsfeedHiddenChannelsPage, error)` | GetNewsfeedHiddenChannels lists the channels hidden from the newsfeed, newest first. |
| `GetNewsfeedInterestCategories` | `GetNewsfeedInterestCategories(ctx context.Context) (*types.NewsfeedInterestCategories, error)` | GetNewsfeedInterestCategories returns the interest categories used for newsfeed recommendations and the IDs of the categories the current user selected. |
| `GetNewsfeedSettings` | `GetNewsfeedSettings(ctx context.Context) (*tg.FeedSettings, error)` | GetNewsfeedSettings returns the newsfeed settings of the current user. |
| `GetNewsfeedSponsoredMessages` | `GetNewsfeedSponsoredMessages(ctx context.Context, forRecommendations bool) (*types.NewsfeedSponsoredMessages, error)` | GetNewsfeedSponsoredMessages returns the sponsored messages of the newsfeed and where to display them. |
| `GetRecommendedNewsfeed` | `GetRecommendedNewsfeed(ctx context.Context, limit int, refresh bool) (*types.NewsfeedRecommendations, error)` | GetRecommendedNewsfeed returns the recommended channel posts of the newsfeed. |
| `ReadNewsfeed` | `ReadNewsfeed(ctx context.Context, position types.NewsfeedPosition, chatFolderID int32) (error)` | ReadNewsfeed marks the newsfeed as read up to the post at position. |
| `ReportNewsfeedSponsoredMessage` | `ReportNewsfeedSponsoredMessage(ctx context.Context, messageID, optionID []byte) (*types.SponsoredMessageReportResult, error)` | ReportNewsfeedSponsoredMessage reports a sponsored newsfeed message to the Telegram moderators. |
| `SearchRecommendedNewsfeed` | `SearchRecommendedNewsfeed(ctx context.Context, query string, limit int) (*types.NewsfeedRecommendations, error)` | SearchRecommendedNewsfeed returns the recommended channel posts of the newsfeed that match a search query. |
| `SetNewsfeedChannelHidden` | `SetNewsfeedChannelHidden(ctx context.Context, chatID int64, hidden bool) (error)` | SetNewsfeedChannelHidden hides a channel from the newsfeed, or shows it again when hidden is false. |
| `SetNewsfeedExpandedView` | `SetNewsfeedExpandedView(ctx context.Context, expanded bool) (*tg.FeedSettings, error)` | SetNewsfeedExpandedView switches the newsfeed between the expanded and the compact view. |
| `SetNewsfeedForYouSettings` | `SetNewsfeedForYouSettings(ctx context.Context, translateToLang string, doNotTranslateLangs []string) (*tg.FeedSettings, error)` | SetNewsfeedForYouSettings sets the translation preferences of the recommendations feed: translateToLang is the target language (ISO 639-1) and doNotTranslateLangs lists source languages to leave untranslated. |
| `SetNewsfeedInterestCategories` | `SetNewsfeedInterestCategories(ctx context.Context, categoryIDs []int32) (error)` | SetNewsfeedInterestCategories replaces the interest categories of the current user with the given category IDs. |
| `SetNewsfeedMessageInterest` | `SetNewsfeedMessageInterest(ctx context.Context, chatID int64, messageID int32, isInteresting bool) (error)` | SetNewsfeedMessageInterest tells Telegram whether the user finds a recommended post interesting, to improve future recommendations. |
| `SetNewsfeedSelectedTab` | `SetNewsfeedSelectedTab(ctx context.Context, openAdded bool) (*tg.FeedSettings, error)` | SetNewsfeedSelectedTab selects the newsfeed tab that opens by default: the feed of newly added channels (openAdded true) or the feed of subscribed channels. |
| `TranslateNewsfeedPosts` | `TranslateNewsfeedPosts(ctx context.Context, posts []tg.InputFeedPostClass, toLang string) ([]*tg.TextWithEntities, error)` | TranslateNewsfeedPosts translates the given posts into the target language and returns the translated texts in input order. |
| `ViewNewsfeedSponsoredMessage` | `ViewNewsfeedSponsoredMessage(ctx context.Context, messageID []byte) (error)` | ViewNewsfeedSponsoredMessage records a view of a sponsored newsfeed message. |

### Folder

chat folders — `*FolderMethods`

| Operation | Signature | Purpose |
|---|---|---|
| `CheckFolderInviteLink` | `CheckFolderInviteLink(ctx context.Context, slug string) (tg.ChatlistInviteClass, error)` | CheckFolderInviteLink inspects a folder invite link without joining it. |
| `CreateFolder` | `CreateFolder(ctx context.Context, filter *tg.DialogFilter) (error)` | CreateFolder creates a new chat folder from the given filter definition. |
| `CreateFolderInviteLink` | `CreateFolderInviteLink(ctx context.Context, folderID int32, title string, chatIDs []int64) (*types.FolderInviteLink, error)` | CreateFolderInviteLink exports a new invite link for a shareable folder. |
| `DeleteFolder` | `DeleteFolder(ctx context.Context, folderID int32) (error)` | DeleteFolder removes a chat folder by ID. |
| `DeleteFolderInviteLink` | `DeleteFolderInviteLink(ctx context.Context, folderID int32, slug string) (error)` | DeleteFolderInviteLink revokes and deletes an exported folder invite link. |
| `EditFolder` | `EditFolder(ctx context.Context, filter *tg.DialogFilter) (error)` | EditFolder saves changes to an existing chat folder. |
| `EditFolderInviteLink` | `EditFolderInviteLink(ctx context.Context, folderID int32, slug, title string, chatIDs []int64) (*types.FolderInviteLink, error)` | EditFolderInviteLink changes the title or shared-chat set of an exported folder invite link, identified by its slug. |
| `ExcludeChat` | `ExcludeChat(ctx context.Context, folderID int32, chatID int64) (error)` | ExcludeChat adds a chat to a folder's exclusion list, so the folder never shows it even when the folder's rules would match. |
| `GetChatsForFolderInviteLink` | `GetChatsForFolderInviteLink(ctx context.Context, folderID int32) ([]*types.Chat, error)` | GetChatsForFolderInviteLink returns the chats of a folder that can be shared through a folder invite link: the channels, supergroups, and forums among the folder's pinned and included chats. |
| `GetFolderInviteLinks` | `GetFolderInviteLinks(ctx context.Context, folderID int32) ([]*types.FolderInviteLink, error)` | GetFolderInviteLinks lists the invite links exported for a shareable folder (chatlist). |
| `GetFolderUpdates` | `GetFolderUpdates(ctx context.Context, folderID int32) (*tg.ChatlistsChatlistUpdates, error)` | GetFolderUpdates lists chats added to a shareable folder since the last join, so the user can accept or hide them. |
| `GetFolders` | `GetFolders(ctx context.Context) ([]*types.Folder, error)` | GetFolders returns the user's chat folders. |
| `GetLeaveFolderSuggestions` | `GetLeaveFolderSuggestions(ctx context.Context, folderID int32) ([]int64, error)` | GetLeaveFolderSuggestions lists chats the server suggests also leaving when leaving a shareable folder. |
| `HideFolderUpdates` | `HideFolderUpdates(ctx context.Context, folderID int32) (error)` | HideFolderUpdates dismisses newly added chats of a shareable folder without joining them. |
| `IncludeChat` | `IncludeChat(ctx context.Context, folderID int32, chatID int64) (error)` | IncludeChat adds a chat to a folder's explicit include list, so the folder always shows it regardless of the folder's rules. |
| `JoinFolderInviteLink` | `JoinFolderInviteLink(ctx context.Context, slug string, chatIDs []int64) (error)` | JoinFolderInviteLink joins a shareable folder via its invite link. |
| `JoinFolderUpdates` | `JoinFolderUpdates(ctx context.Context, folderID int32, chatIDs []int64) (error)` | JoinFolderUpdates accepts newly added chats of a shareable folder. |
| `LeaveFolder` | `LeaveFolder(ctx context.Context, folderID int32, chatIDs []int64) (error)` | LeaveFolder leaves a shareable folder. |
| `PinChatInFolder` | `PinChatInFolder(ctx context.Context, folderID int32, chatID int64) (error)` | PinChatInFolder pins a chat inside a folder, keeping it at the top of the folder's chat list. |
| `RemoveChatFromFolder` | `RemoveChatFromFolder(ctx context.Context, folderID int32, chatID int64) (error)` | RemoveChatFromFolder removes every reference to a chat from a folder: pin, include, and exclude entries. |
| `ReorderFolders` | `ReorderFolders(ctx context.Context, order []int32) (error)` | ReorderFolders changes the order of chat folders. |
| `ToggleFolderTags` | `ToggleFolderTags(ctx context.Context, areTagsEnabled bool) (error)` | ToggleFolderTags enables or disables the folder tags shown next to chats that belong to a chat folder. |
| `UpdateFolderColor` | `UpdateFolderColor(ctx context.Context, folderID int32, color int32) (error)` | UpdateFolderColor sets the accent color of a folder. |

### InviteLink

invite links and join requests — `*InviteLinkMethods`

| Operation | Signature | Purpose |
|---|---|---|
| `ApproveAllChatJoinRequests` | `ApproveAllChatJoinRequests(ctx context.Context, chatID int64, inviteLink string) (error)` | ApproveAllChatJoinRequests approves every pending join request of a chat, or only those sent through inviteLink when it is given. |
| `ApproveChatJoinRequest` | `ApproveChatJoinRequest(ctx context.Context, chatID int64, userID int64) (error)` | ApproveChatJoinRequest approves a pending join request from a user for a chat that requires admin approval. |
| `CreateChatInviteLink` | `CreateChatInviteLink(ctx context.Context, chatID int64, opts ...*InviteLinkOption) (*types.ChatInviteLink, error)` | CreateChatInviteLink generates a new invite link for the specified chat. |
| `DeclineAllChatJoinRequests` | `DeclineAllChatJoinRequests(ctx context.Context, chatID int64, inviteLink string) (error)` | DeclineAllChatJoinRequests declines every pending join request of a chat, or only those sent through inviteLink when it is given. |
| `DeclineChatJoinRequest` | `DeclineChatJoinRequest(ctx context.Context, chatID int64, userID int64) (error)` | DeclineChatJoinRequest declines (rejects) a pending join request from a user. |
| `DeleteChatAdminInviteLinks` | `DeleteChatAdminInviteLinks(ctx context.Context, chatID int64, adminID int64) (error)` | DeleteChatAdminInviteLinks deletes every revoked invite link an administrator of the chat ever created. |
| `DeleteChatInviteLink` | `DeleteChatInviteLink(ctx context.Context, chatID int64, link string) (error)` | DeleteChatInviteLink permanently deletes an invite link. |
| `EditChatInviteLink` | `EditChatInviteLink(ctx context.Context, chatID int64, link string, opts ...*InviteLinkOption) (*types.ChatInviteLink, error)` | EditChatInviteLink modifies an existing invite link's properties (expiration, usage limit, title). |
| `ExportChatInviteLink` | `ExportChatInviteLink(ctx context.Context, chatID int64) (string, error)` | ExportChatInviteLink creates a new primary invite link for the specified chat and returns the link string. |
| `GetChatAdminInviteLinks` | `GetChatAdminInviteLinks(ctx context.Context, chatID int64, adminID int64, limit int, opts ...*params.GetChatAdminInviteLinks) ([]*types.ChatInviteLink, error)` | GetChatAdminInviteLinks returns the invite links an administrator created for a chat, fetching as many pages as needed to reach the limit (0 returns every link). |
| `GetChatAdminInviteLinksCount` | `GetChatAdminInviteLinksCount(ctx context.Context, chatID int64, adminID int64, revoked bool) (int32, error)` | GetChatAdminInviteLinksCount returns how many invite links an administrator of the chat created, counting only revoked ones when revoked is true. |
| `GetChatAdminsWithInviteLinks` | `GetChatAdminsWithInviteLinks(ctx context.Context, chatID int64) ([]*types.ChatAdminWithInviteLinks, error)` | GetChatAdminsWithInviteLinks returns every administrator of the chat who created invite links, with how many active and revoked links each has. |
| `GetChatInviteLink` | `GetChatInviteLink(ctx context.Context, chatID int64, link string) (*types.ChatInviteLink, error)` | GetChatInviteLink retrieves an existing exported invite link for the specified chat. |
| `GetChatInviteLinkJoiners` | `GetChatInviteLinkJoiners(ctx context.Context, chatID int64, link string, limit int) ([]*types.ChatInviteLinkJoiner, error)` | GetChatInviteLinkJoiners returns the users who joined the chat through an invite link, fetching as many pages as needed to reach the limit (0 returns every joiner). |
| `GetChatInviteLinkJoinersCount` | `GetChatInviteLinkJoinersCount(ctx context.Context, chatID int64, inviteLink string) (int32, error)` | GetChatInviteLinkJoinersCount returns how many users joined the chat through inviteLink. |
| `GetChatJoinRequests` | `GetChatJoinRequests(ctx context.Context, chatID int64, limit int, query string) ([]*types.ChatJoinRequest, error)` | GetChatJoinRequests returns the pending requests to join the chat, fetching as many pages as needed to reach the limit (0 returns every request). |
| `RevokeChatInviteLink` | `RevokeChatInviteLink(ctx context.Context, chatID int64, link string) (*types.ChatInviteLink, error)` | RevokeChatInviteLink revokes an existing invite link, preventing new users from joining with it. |

### Message

message lifecycle — `*MessageMethods`

| Operation | Signature | Purpose |
|---|---|---|
| `AddChecklistTasks` | `AddChecklistTasks(ctx context.Context, chatID int64, messageID int32, tasks []*tg.TodoItem) (error)` | AddChecklistTasks appends tasks to a checklist (todo-list) message. |
| `AddPollOption` | `AddPollOption(ctx context.Context, chatID int64, messageID int32, option *types.InputPollOption) (error)` | AddPollOption adds an answer option to a poll or quiz that is open to new options. |
| `ApproveSuggestedPost` | `ApproveSuggestedPost(ctx context.Context, chatID int64, messageID int32, scheduleDate *int32) (error)` | ApproveSuggestedPost approves a suggested post for publishing, optionally rescheduling it to scheduleDate (Unix time). |
| `ComposeTextWithAI` | `ComposeTextWithAI(ctx context.Context, text *tg.TextWithEntities, translateToLanguageCode string, styleName string, addEmojis *bool) (*tg.TextWithEntities, error)` | ComposeTextWithAI rewrites a text with Telegram's AI assistant: it translates it to translateToLanguageCode (an ISO 639-1 code, empty for the client's language), restyles it to styleName (for example "poetic"), and optionally adds emojis. |
| `CopyMediaGroup` | `CopyMediaGroup(ctx context.Context, chatID int64, fromChatID int64, groupedID int64) ([]*types.Message, error)` | CopyMediaGroup copies an entire album (grouped media messages) from one chat to another as a new album without forwarding attribution. |
| `CopyMessage` | `CopyMessage(ctx context.Context, chatID int64, fromChatID int64, messageID int32, opts ...*params.CopyMessage) (int64, error)` | CopyMessage copies a single message from one chat to another without indicating it was forwarded. |
| `DeclineSuggestedPost` | `DeclineSuggestedPost(ctx context.Context, chatID int64, messageID int32, comment string) (error)` | DeclineSuggestedPost declines a suggested post, optionally telling the sender why through comment. |
| `DeleteChatHistory` | `DeleteChatHistory(ctx context.Context, chatID int64, maxID int32, revoke bool) (int, error)` | DeleteChatHistory deletes the entire message history of a chat for the current user. |
| `DeleteDirectMessagesChatTopicHistory` | `DeleteDirectMessagesChatTopicHistory(ctx context.Context, chatID int64, topicID int64, maxID int32, minDate *time.Time, maxDate *time.Time) (int, error)` | DeleteDirectMessagesChatTopicHistory deletes the history of one topic of a channel's direct-messages group and returns how many messages were removed. |
| `DeleteMessages` | `DeleteMessages(ctx context.Context, chatID int64, messageIDs []int32, opts ...*params.DeleteMessages) (int, error)` | DeleteMessages removes the specified messages from a chat. |
| `DeletePollOption` | `DeletePollOption(ctx context.Context, chatID int64, messageID int32, option string) (error)` | DeletePollOption removes the answer option whose bytes are option from a poll; for text options that is the option text itself. |
| `DownloadMedia` | `DownloadMedia(ctx context.Context, media types.Media, thumbSize string, opts *params.Download) ([]byte, error)` | DownloadMedia resolves the file location from the given Media interface and downloads its contents into memory. |
| `DownloadMediaToFile` | `DownloadMediaToFile(ctx context.Context, media types.Media, thumbSize string, filePath string, fileSize int64, opts *params.Download) (error)` | DownloadMediaToFile resolves the file location from the given Media interface and downloads it directly to disk. |
| `DownloadMediaToWriter` | `DownloadMediaToWriter(ctx context.Context, media types.Media, thumbSize string, w io.Writer, opts *params.Download) (int64, error)` | DownloadMediaToWriter resolves the file location from the given Media interface and streams the download into w as chunks arrive, returning the total number of bytes written. |
| `EditInlineCaption` | `EditInlineCaption(ctx context.Context, inlineMessageID tg.InputBotInlineMessageIDClass, caption string, opts ...*EditInlineOpts) (bool, error)` | EditInlineCaption edits the caption of an inline media message sent via the bot. |
| `EditInlineMedia` | `EditInlineMedia(ctx context.Context, inlineMessageID tg.InputBotInlineMessageIDClass, media tg.InputMediaClass, opts ...*EditInlineOpts) (bool, error)` | EditInlineMedia edits the media attachment of an inline message sent via the bot. |
| `EditInlineReplyMarkup` | `EditInlineReplyMarkup(ctx context.Context, inlineMessageID tg.InputBotInlineMessageIDClass, replyMarkup tg.ReplyMarkupClass) (bool, error)` | EditInlineReplyMarkup replaces the inline keyboard of an inline message. |
| `EditInlineRichMessage` | `EditInlineRichMessage(ctx context.Context, inlineMessageID tg.InputBotInlineMessageIDClass, rm tg.InputRichMessageClass, opts ...*EditInlineOpts) (bool, error)` | EditInlineRichMessage replaces the content of an inline message with a rich message (Bot API 10.1 InputRichMessageContent editing). |
| `EditInlineText` | `EditInlineText(ctx context.Context, inlineMessageID tg.InputBotInlineMessageIDClass, text string, opts ...*EditInlineOpts) (bool, error)` | EditInlineText edits the text content of an inline message sent via the bot. |
| `EditInlineWidgetData` | `EditInlineWidgetData(ctx context.Context, inlineMessageID tg.InputBotInlineMessageIDClass, publicData, chatData string) (error)` | EditInlineWidgetData updates the public or per-chat data of a widget message sent through the inline mode of the logged-in bot. |
| `EditLiveLocation` | `EditLiveLocation(ctx context.Context, chatID int64, messageID int32, lat, lng float64) (*types.Message, error)` | EditLiveLocation updates the coordinates of a live-location message. |
| `EditMessageCaption` | `EditMessageCaption(ctx context.Context, chatID int64, messageID int32, caption string, opts ...*params.EditMessage) (*types.Message, error)` | EditMessageCaption changes the caption of a media message (photo, video, document, etc.). |
| `EditMessageChecklist` | `EditMessageChecklist(ctx context.Context, chatID int64, messageID int32, checklist *types.InputChecklist, opts ...*params.EditMessage) (*types.Message, error)` | EditMessageChecklist replaces the title and tasks of a checklist message, and optionally its reply markup. |
| `EditMessageMedia` | `EditMessageMedia(ctx context.Context, chatID int64, messageID int32, media tg.InputMediaClass, opts ...*params.EditMessage) (*types.Message, error)` | EditMessageMedia replaces the media content of an existing message (photo, video, document, etc.) with new media. |
| `EditMessageReplyMarkup` | `EditMessageReplyMarkup(ctx context.Context, chatID int64, messageID int32, replyMarkup tg.ReplyMarkupClass) (*types.Message, error)` | EditMessageReplyMarkup changes only the inline keyboard (reply markup) of an existing message without modifying its text or media. |
| `EditMessageText` | `EditMessageText(ctx context.Context, chatID int64, messageID int32, text string, opts ...*params.EditMessage) (*types.Message, error)` | EditMessageText modifies the text content of an existing message. |
| `EditMessageWidgetData` | `EditMessageWidgetData(ctx context.Context, chatID int64, messageID int32, publicData, chatData string) (*types.Message, error)` | EditMessageWidgetData updates the public or per-chat data of a widget message in place and returns the updated message. |
| `EditWidgetData` | `EditWidgetData(ctx context.Context, widgetID int64, publicData string, cacheTime int32) (error)` | EditWidgetData updates the public data of a shared widget by its widget ID. |
| `FixTextWithAI` | `FixTextWithAI(ctx context.Context, text *tg.TextWithEntities) (*tg.TextWithEntities, error)` | FixTextWithAI proofreads a text with Telegram's AI assistant and returns the corrected text. |
| `ForwardMediaGroup` | `ForwardMediaGroup(ctx context.Context, chatID int64, fromChatID int64, messageIDs []int32, opts ...*params.ForwardMessages) ([]*types.Message, error)` | ForwardMediaGroup forwards a group of media messages (an album) from one chat to another. |
| `ForwardMessages` | `ForwardMessages(ctx context.Context, chatID int64, fromChatID int64, messageIDs []int32, opts ...*params.ForwardMessages) ([]*types.Message, error)` | ForwardMessages forwards one or more messages from a source chat to a destination chat. |
| `GetAvailableEffects` | `GetAvailableEffects(ctx context.Context) ([]*types.AvailableEffect, error)` | GetAvailableEffects returns the message effects the account can use. |
| `GetAvailableReactions` | `GetAvailableReactions(ctx context.Context, hash int32) (*types.ReactionList, error)` |  |
| `GetChatHistory` | `GetChatHistory(ctx context.Context, chatID int64, limit int, offsetID int32, opts ...*params.GetChatHistory) ([]*types.Message, error)` | GetChatHistory retrieves messages from the history of a chat, fetching as many pages as needed to reach the limit. |
| `GetChatHistoryCount` | `GetChatHistoryCount(ctx context.Context, chatID int64) (int, error)` | GetChatHistoryCount returns the total number of messages in the specified chat. |
| `GetDirectMessagesChatTopicHistory` | `GetDirectMessagesChatTopicHistory(ctx context.Context, chatID int64, topicID int64, limit int, offset int, offsetID int32, offsetDate int32, minID int32, maxID int32, reverse bool) ([]*types.Message, error)` | GetDirectMessagesChatTopicHistory returns the history of one topic of a channel's direct-messages group, fetching as many pages as needed to reach the limit (0 returns the whole history). |
| `GetDiscussionMessage` | `GetDiscussionMessage(ctx context.Context, chatID int64, messageID int32) (*types.Message, error)` |  |
| `GetDiscussionReplies` | `GetDiscussionReplies(ctx context.Context, chatID int64, messageID int32, limit int, offsetID int32) ([]*types.Message, error)` | GetDiscussionReplies returns the replies to a discussion post, fetching as many pages as needed to reach the limit (0 returns every reply). |
| `GetDiscussionRepliesCount` | `GetDiscussionRepliesCount(ctx context.Context, chatID int64, messageID int32) (int, error)` |  |
| `GetMainWebApp` | `GetMainWebApp(ctx context.Context, chatID int64, botUserID int64, opts ...*params.WebView) (string, error)` | GetMainWebApp returns the URL of a bot's Main Mini App, the one opened from the menu button, in the context of a chat. |
| `GetMediaGroup` | `GetMediaGroup(ctx context.Context, chatID int64, messageID int32) ([]*types.Message, error)` | GetMediaGroup retrieves all messages belonging to the same album (grouped media) as the specified message. |
| `GetMessageReactionsList` | `GetMessageReactionsList(ctx context.Context, chatID int64, messageID int32, reaction *types.Reaction, offset string, limit int32) (*types.PeerReactionList, error)` |  |
| `GetMessages` | `GetMessages(ctx context.Context, chatID int64, messageIDs []int32) ([]*types.Message, error)` | GetMessages retrieves one or more messages by their IDs from a specific chat. |
| `GetRichMessage` | `GetRichMessage(ctx context.Context, chatID int64, messageID int32) (*tg.RichMessage, error)` | GetRichMessage fetches the rendered rich message content of an existing message via messages.getRichMessage. |
| `GetScheduledMessages` | `GetScheduledMessages(ctx context.Context, chatID int64, messageIDs []int32) ([]*types.Message, error)` | GetScheduledMessages retrieves scheduled messages of a chat. |
| `GetUserPersonalChatMessages` | `GetUserPersonalChatMessages(ctx context.Context, userID int64, limit int, minID int32, maxID int32) ([]*types.Message, error)` | GetUserPersonalChatMessages returns the latest posts of the personal channel linked to a user's profile, newest first. |
| `GetWebAppLinkURL` | `GetWebAppLinkURL(ctx context.Context, chatID int64, botUserID int64, webAppShortName string, allowWriteAccess bool, opts ...*params.WebView) (string, error)` | GetWebAppLinkURL returns the URL of a bot's Mini App identified by its short name, in the context of a chat. |
| `GetWebAppURL` | `GetWebAppURL(ctx context.Context, botUserID int64, url string, opts ...*params.WebView) (string, error)` | GetWebAppURL returns the URL from which a bot's Mini App is opened: from the side menu when url is empty, or from the Mini App itself otherwise. |
| `GetWidgetPublicData` | `GetWidgetPublicData(ctx context.Context, chatID int64, messageID int32, hash int64) (*WidgetPublicData, error)` | GetWidgetPublicData fetches the public data of a widget message. |
| `MarkChecklistTasksAsDone` | `MarkChecklistTasksAsDone(ctx context.Context, chatID int64, messageID int32, done, undone []int32) (error)` | MarkChecklistTasksAsDone toggles the completion state of checklist tasks: the tasks in done are marked completed, the tasks in undone are reverted. |
| `OpenWebApp` | `OpenWebApp(ctx context.Context, chatID int64, botUserID int64, url string, opts ...*params.WebView) (string, error)` | OpenWebApp returns the URL a bot's Mini App is opened at from the bot menu (when url is empty) or from a keyboard button (when url is set), in the context of a chat. |
| `PinMessage` | `PinMessage(ctx context.Context, chatID int64, messageID int32, opts ...*params.PinMessage) (*types.Message, error)` | PinMessage pins a message to the top of the specified chat. |
| `ReadChannelHistory` | `ReadChannelHistory(ctx context.Context, chatID int64, maxID int32) (error)` | ReadChannelHistory marks channel/supergroup history as read up to and including maxID. |
| `ReadChatHistory` | `ReadChatHistory(ctx context.Context, chatID int64, maxID int32) (error)` | ReadChatHistory marks the chat history of the specified chat as read up to and including maxID. |
| `ReadMentions` | `ReadMentions(ctx context.Context, chatID int64) (error)` | ReadMentions marks all unread mentions (@-mentions and quote replies) in the specified chat as read. |
| `ReadReactions` | `ReadReactions(ctx context.Context, chatID int64) (error)` | ReadReactions marks all unread reaction notifications in the specified chat as read. |
| `RetractVote` | `RetractVote(ctx context.Context, chatID int64, messageID int32) (error)` |  |
| `SearchGlobal` | `SearchGlobal(ctx context.Context, query string, opts ...*SearchGlobalOption) ([]*types.Message, error)` | SearchGlobal performs a global search across all of the user's chats for messages matching the given query, fetching as many pages as needed to reach the limit (0 returns every match). |
| `SearchGlobalCount` | `SearchGlobalCount(ctx context.Context, query string) (int32, error)` | SearchGlobalCount returns the total number of messages matching the query across all of the user's chats. |
| `SearchMessages` | `SearchMessages(ctx context.Context, chatID int64, query string, opts ...*SearchMessagesOption) ([]*types.Message, error)` | SearchMessages searches for messages within a specific chat matching the given query string, fetching as many pages as needed to reach the limit (0 returns every match). |
| `SearchMessagesCount` | `SearchMessagesCount(ctx context.Context, chatID int64, query string) (int32, error)` | SearchMessagesCount returns the total number of messages matching the query within a specific chat. |
| `SearchPosts` | `SearchPosts(ctx context.Context, query, hashtag string, offsetRate int32, offsetID int32, offsetPeer int64, limit int) (*SearchPostsResult, error)` | SearchPosts searches public posts by hashtag or free-text query, ordered from oldest to newest, fetching as many pages as needed to reach the limit (0 returns every match). |
| `SendAnimation` | `SendAnimation(ctx context.Context, chatID int64, file *InputFile, caption string, opts ...*params.SendAnimation) (*types.Message, error)` |  |
| `SendAudio` | `SendAudio(ctx context.Context, chatID int64, file *InputFile, caption string, opts ...*params.SendAudio) (*types.Message, error)` |  |
| `SendCachedMedia` | `SendCachedMedia(ctx context.Context, chatID int64, fileID string, opts *params.SendMessage) (*types.Message, error)` | SendCachedMedia sends a previously uploaded file referenced by its file ID. |
| `SendChatAction` | `SendChatAction(ctx context.Context, chatID int64, action tg.SendMessageActionClass) (error)` | SendChatAction sends a chat action indicator to the specified chat, such as "typing" or "uploading photo". |
| `SendChecklist` | `SendChecklist(ctx context.Context, chatID int64, checklist *types.InputChecklist, opts ...*params.SendChecklist) (*types.Message, error)` | SendChecklist sends a checklist message: a titled list of tasks that members of the chat can append to or tick off when the checklist allows it. |
| `SendContact` | `SendContact(ctx context.Context, chatID int64, phoneNumber, firstName, lastName string, opts ...*params.SendContact) (*types.Message, error)` | SendContact sends a contact card (vCard) as a message to the specified chat. |
| `SendDice` | `SendDice(ctx context.Context, chatID int64, opts ...*params.SendDice) (*types.Message, error)` | SendDice sends an animated dice (or other animated emoji) message to the specified chat. |
| `SendDocument` | `SendDocument(ctx context.Context, chatID int64, file *InputFile, caption string, opts ...*params.SendDocument) (*types.Message, error)` |  |
| `SendGame` | `SendGame(ctx context.Context, chatID int64, gameShortName string, opts ...*params.SendMessage) (*types.Message, error)` | SendGame sends a game message to the specified chat. |
| `SendLivePhoto` | `SendLivePhoto(ctx context.Context, chatID int64, file *InputFile, ttlSeconds int32, caption string, opts ...*params.SendPhoto) (*types.Message, error)` | SendLivePhoto sends a photo marked as a self-destructing live photo with the given time-to-live in seconds. |
| `SendLocation` | `SendLocation(ctx context.Context, chatID int64, lat, lng float64, opts ...*params.SendLocation) (*types.Message, error)` | SendLocation sends a geographic point (latitude/longitude) as a message to the specified chat. |
| `SendMedia` | `SendMedia(ctx context.Context, chatID int64, media tg.InputMediaClass, caption string, opts ...*params.SendMessage) (*types.Message, error)` | SendMedia sends a media-attached message (photo, document, video, etc.) to the specified chat. |
| `SendMediaGroup` | `SendMediaGroup(ctx context.Context, chatID int64, items []*tg.InputSingleMedia, opts ...*params.SendMessage) ([]*types.Message, error)` | SendMediaGroup sends an album of media items (multiple photos, videos, or documents) as a single grouped message to the specified chat. |
| `SendMessage` | `SendMessage(ctx context.Context, chatID int64, text string, opts ...*params.SendMessage) (*types.Message, error)` | SendMessage sends a plain text message to the specified chat. |
| `SendMessageDraft` | `SendMessageDraft(ctx context.Context, chatID int64, text string, opts ...*params.SendMessage) (*types.Message, error)` |  |
| `SendPaidMedia` | `SendPaidMedia(ctx context.Context, chatID int64, starsAmount int64, media []PaidMediaItem, caption string, payload string, opts ...*params.SendMessage) (*types.Message, error)` | SendPaidMedia sends photos or videos the recipients must pay starsAmount Stars to unlock, and returns the message that carries them. |
| `SendPaidReaction` | `SendPaidReaction(ctx context.Context, chatID int64, messageID int32, amount int64, opts ...*params.SendPaidReactionOption) (error)` |  |
| `SendPhoto` | `SendPhoto(ctx context.Context, chatID int64, file *InputFile, caption string, opts ...*params.SendPhoto) (*types.Message, error)` | SendPhoto uploads a photo and sends it to the specified chat. |
| `SendPoll` | `SendPoll(ctx context.Context, chatID int64, question string, options []string, opts ...*params.SendPoll) (*types.Message, error)` | SendPoll sends a poll question with the given answer options to the specified chat. |
| `SendReaction` | `SendReaction(ctx context.Context, chatID int64, messageID int32, reactions []types.Reaction, opts ...*params.SendReactionOption) (error)` |  |
| `SendRichMessage` | `SendRichMessage(ctx context.Context, chatID int64, rm tg.InputRichMessageClass, opts ...*params.SendMessage) (*types.Message, error)` | SendRichMessage sends a rich message (Bot API sendRichMessage). |
| `SendRichMessageHTML` | `SendRichMessageHTML(ctx context.Context, chatID int64, html string, opts ...*params.SendMessage) (*types.Message, error)` | SendRichMessageHTML sends a rich message built from Telegram HTML markup. |
| `SendRichMessageMarkdown` | `SendRichMessageMarkdown(ctx context.Context, chatID int64, markdown string, opts ...*params.SendMessage) (*types.Message, error)` | SendRichMessageMarkdown sends a rich message built from Telegram Markdown markup. |
| `SendScreenshotNotification` | `SendScreenshotNotification(ctx context.Context, chatID int64, replyToMessageID int32) (error)` | SendScreenshotNotification sends the secret-chat screenshot notification service message into a chat. |
| `SendSharedWidget` | `SendSharedWidget(ctx context.Context, chatID int64, widgetID int64, chatData, caption string, opts ...*params.SendMessage) (*types.Message, error)` | SendSharedWidget sends a shared widget the logged-in bot created earlier, identified by widgetID, to a chat. |
| `SendSticker` | `SendSticker(ctx context.Context, chatID int64, file *InputFile, opts ...*params.SendSticker) (*types.Message, error)` |  |
| `SendVenue` | `SendVenue(ctx context.Context, chatID int64, lat, lng float64, title, address string, opts ...*params.SendVenue) (*types.Message, error)` | SendVenue sends a venue (a named location with an address) as a message to the specified chat. |
| `SendVideo` | `SendVideo(ctx context.Context, chatID int64, file *InputFile, caption string, opts ...*params.SendVideo) (*types.Message, error)` |  |
| `SendVideoNote` | `SendVideoNote(ctx context.Context, chatID int64, file *InputFile, opts ...*params.SendVideoNote) (*types.Message, error)` |  |
| `SendVoice` | `SendVoice(ctx context.Context, chatID int64, file *InputFile, caption string, opts ...*params.SendVoice) (*types.Message, error)` |  |
| `SendWidget` | `SendWidget(ctx context.Context, chatID int64, width, height int32, html string, opts ...*params.SendWidget) (*types.Message, error)` | SendWidget sends an interactive HTML widget message. |
| `SetDirectMessagesChatTopicIsMarkedAsUnread` | `SetDirectMessagesChatTopicIsMarkedAsUnread(ctx context.Context, chatID int64, topicID int64, unread bool) (error)` | SetDirectMessagesChatTopicIsMarkedAsUnread marks or unmarks one topic of a channel's direct-messages group as unread. |
| `StartBot` | `StartBot(ctx context.Context, botID int64, chatID int64, startParam string) (error)` | StartBot starts a conversation with a bot in the given chat, delivering the deep-link start parameter. |
| `StartMessageDraft` | `StartMessageDraft(ctx context.Context, chatID int64, opts ...*DraftOpts) (*MessageDraft, error)` | StartMessageDraft resolves the target chat and returns a streaming plain text draft bound to it. |
| `StartRichMessageDraft` | `StartRichMessageDraft(ctx context.Context, chatID int64, opts ...*DraftOpts) (*RichMessageDraft, error)` | StartRichMessageDraft resolves the target chat and returns a streaming rich message draft bound to it. |
| `StopLiveLocation` | `StopLiveLocation(ctx context.Context, chatID int64, messageID int32) (*types.Message, error)` | StopLiveLocation terminates a live-location message, keeping the last known coordinates. |
| `StopPoll` | `StopPoll(ctx context.Context, chatID int64, messageID int32) (error)` |  |
| `StreamMedia` | `StreamMedia(ctx context.Context, input any, opts *params.Download) (_, error)` | StreamMedia downloads media from a message or media object chunk by chunk, returning a channel that yields [StreamChunk] values. |
| `SummarizeMessage` | `SummarizeMessage(ctx context.Context, chatID int64, messageID int32) (*tg.TextWithEntities, error)` | SummarizeMessage asks the server to summarize a message and returns the summary as formatted text. |
| `TranslateMessageText` | `TranslateMessageText(ctx context.Context, chatID int64, messageIDs []int32, toLang string) ([]*tg.TextWithEntities, error)` | TranslateMessageText translates the given messages of a chat into the target language and returns the translated texts in input order. |
| `TranslateText` | `TranslateText(ctx context.Context, texts []*tg.TextWithEntities, toLang string) ([]*tg.TextWithEntities, error)` | TranslateText translates raw formatted texts into the target language and returns the translated texts in input order. |
| `UnpinAllMessages` | `UnpinAllMessages(ctx context.Context, chatID int64) (int, error)` | UnpinAllMessages removes all pinned messages from the specified chat in a single operation. |
| `UnpinMessage` | `UnpinMessage(ctx context.Context, chatID int64, messageID int32) (*types.Message, error)` | UnpinMessage removes a single message from the pinned messages list in the specified chat. |
| `ViewMessages` | `ViewMessages(ctx context.Context, chatID int64, messageIDs []int32, increment bool) ([]int32, error)` |  |
| `VotePoll` | `VotePoll(ctx context.Context, chatID int64, messageID int32, options [][]byte) (error)` |  |

### Password

cloud password — `*PasswordMethods`

| Operation | Signature | Purpose |
|---|---|---|
| `ChangeCloudPassword` | `ChangeCloudPassword(ctx context.Context, currentPassword, newPassword, newHint string) (error)` | ChangeCloudPassword changes the existing cloud password to newPassword with the given newHint. |
| `EnableCloudPassword` | `EnableCloudPassword(ctx context.Context, password, hint string) (error)` | EnableCloudPassword enables two-factor authentication by setting a cloud password on the account. |
| `RemoveCloudPassword` | `RemoveCloudPassword(ctx context.Context, password string) (error)` | RemoveCloudPassword disables two-factor authentication by removing the cloud password from the account. |
| `ResetCloudPassword` | `ResetCloudPassword(ctx context.Context) (*ResetCloudPasswordResult, error)` | ResetCloudPassword starts resetting the cloud password when the current one is forgotten. |

### Payment

payments, stars, gifts — `*PaymentMethods`

| Operation | Signature | Purpose |
|---|---|---|
| `AnswerPreCheckoutQuery` | `AnswerPreCheckoutQuery(ctx context.Context, queryID int64, ok bool, errorMessage string) (error)` | AnswerPreCheckoutQuery responds to a pre-checkout query, approving or rejecting the payment. |
| `AnswerShippingQuery` | `AnswerShippingQuery(ctx context.Context, queryID int64, ok bool, options []*tg.ShippingOption) (error)` | AnswerShippingQuery responds to a shipping query with available shipping options. |
| `ApplyGiftCode` | `ApplyGiftCode(ctx context.Context, slug string) (error)` | ApplyGiftCode redeems a gift code (Telegram Premium or Stars) for the logged-in user. |
| `AssignAppStoreTransaction` | `AssignAppStoreTransaction(ctx context.Context, receipt []byte, purpose tg.InputStorePaymentPurposeClass) (error)` | AssignAppStoreTransaction applies an App Store in-app purchase receipt to its purpose. |
| `AssignPlayMarketTransaction` | `AssignPlayMarketTransaction(ctx context.Context, receiptJSON string, purpose tg.InputStorePaymentPurposeClass) (error)` | AssignPlayMarketTransaction applies a Google Play in-app purchase receipt (a JSON payload) to its purpose. |
| `BuyResaleGift` | `BuyResaleGift(ctx context.Context, slug string, recipientID int64, opts ...*params.BuyGift) (*types.Message, error)` |  |
| `CanPurchaseFromStore` | `CanPurchaseFromStore(ctx context.Context, purpose tg.InputStorePaymentPurposeClass) (bool, error)` | CanPurchaseFromStore checks whether a store purchase (Premium, Stars, gifts) is available for the given purpose before opening the store flow. |
| `CancelStarsSubscriptionByBot` | `CancelStarsSubscriptionByBot(ctx context.Context, userID int64, chargeID string, restore bool) (error)` | CancelStarsSubscriptionByBot cancels a user's subscription to the logged-in bot's paid channel; restore re-enables a previously canceled subscription. |
| `ChangeStarsSubscription` | `ChangeStarsSubscription(ctx context.Context, botID int64, subscriptionID string, canceled bool) (error)` | ChangeStarsSubscription cancels (or re-enables) one of the logged-in user's Stars subscriptions with a bot. |
| `CheckCanSendGift` | `CheckCanSendGift(ctx context.Context, giftID int64) (error)` | CheckCanSendGift verifies the logged-in user may send a specific gift (age, privacy, and regional restrictions included) before attempting it. |
| `CheckGiftCode` | `CheckGiftCode(ctx context.Context, slug string) (*tg.PaymentsCheckedGiftCode, error)` | CheckGiftCode inspects a gift-code slug without redeeming it. |
| `ClearSavedPaymentInfo` | `ClearSavedPaymentInfo(ctx context.Context, info, credentials bool) (error)` | ClearSavedPaymentInfo deletes the saved shipping info and/or payment credentials. |
| `ConnectStarRef` | `ConnectStarRef(ctx context.Context, peerID, botID int64) ([]ConnectedStarRef, error)` | ConnectStarRef joins a bot's affiliate program, returning the peer's referral link. |
| `ConvertGift` | `ConvertGift(ctx context.Context, gift tg.InputSavedStarGiftClass) (error)` |  |
| `CraftGift` | `CraftGift(ctx context.Context, gifts []tg.InputSavedStarGiftClass) (*types.CraftGiftResult, error)` | CraftGift crafts several upgraded gifts into a new one. |
| `CreateGiftCollection` | `CreateGiftCollection(ctx context.Context, chatID int64, title string, gifts []tg.InputSavedStarGiftClass) (*tg.StarGiftCollection, error)` | CreateGiftCollection groups owned gifts into a named showcase collection on the giver's profile. |
| `CreateInvoiceLink` | `CreateInvoiceLink(ctx context.Context, invoice *tg.InputMediaInvoice) (string, error)` | CreateInvoiceLink exports an invoice to a payment link. |
| `DeleteGift` | `DeleteGift(ctx context.Context, gift tg.InputSavedStarGiftClass) (error)` | DeleteGift deletes a gift from the gifts page of the logged-in user. |
| `DeleteGiftCollection` | `DeleteGiftCollection(ctx context.Context, chatID int64, collectionID int32) (error)` | DeleteGiftCollection deletes a gift collection. |
| `DropGiftOriginalDetails` | `DropGiftOriginalDetails(ctx context.Context, gift tg.InputSavedStarGiftClass, starCount int64) (error)` | DropGiftOriginalDetails removes the original sender and recipient from an upgraded gift, paying starCount Stars for it (0 accepts the server's price). |
| `EditConnectedStarRef` | `EditConnectedStarRef(ctx context.Context, peerID int64, link string, revoked bool) ([]ConnectedStarRef, error)` | EditConnectedStarRef revokes or restores one of the peer's referral links. |
| `FulfillStarsSubscription` | `FulfillStarsSubscription(ctx context.Context, subscriberID int64, subscriptionID string) (error)` | FulfillStarsSubscription charges the subscriber for the next period of a bot's Stars subscription. |
| `GetActiveGiftAuctions` | `GetActiveGiftAuctions(ctx context.Context, hash int64) ([]*tg.StarGiftActiveAuctionState, error)` | GetActiveGiftAuctions lists currently running gift auctions. |
| `GetChatGifts` | `GetChatGifts(ctx context.Context, chatID int64, opts ...*params.GetGifts) ([]*types.Gift, string, error)` | GetChatGifts returns the gifts a chat received and kept, fetching as many pages as needed to reach the limit of opts (0 returns every gift). |
| `GetChatGiftsCount` | `GetChatGiftsCount(ctx context.Context, chatID int64) (int32, error)` | GetChatGiftsCount returns how many gifts a chat's profile displays. |
| `GetConnectedStarRef` | `GetConnectedStarRef(ctx context.Context, peerID, botID int64) ([]ConnectedStarRef, error)` | GetConnectedStarRef returns the peer's affiliate connection with one bot, or an empty slice when the peer has not joined that program. |
| `GetConnectedStarRefs` | `GetConnectedStarRefs(ctx context.Context, peerID int64, offsetDate int32, offsetLink string, limit int32) ([]ConnectedStarRef, error)` | GetConnectedStarRefs lists the affiliate programs a peer has joined, newest first. |
| `GetGiftAuctionAcquiredGifts` | `GetGiftAuctionAcquiredGifts(ctx context.Context, giftID int64) (*tg.PaymentsStarGiftAuctionAcquiredGifts, error)` | GetGiftAuctionAcquiredGifts lists the gifts acquired through auctions by a user's resale bot. |
| `GetGiftAuctionState` | `GetGiftAuctionState(ctx context.Context, auction tg.InputStarGiftAuctionClass, version int32) (tg.StarGiftAuctionStateClass, error)` | GetGiftAuctionState returns the live state of a gift auction; pass the last seen version to receive only changes. |
| `GetGiftCollections` | `GetGiftCollections(ctx context.Context, chatID int64, hash int64) ([]*tg.StarGiftCollection, error)` | GetGiftCollections lists a profile's gift collections. |
| `GetGiftUpgradePreview` | `GetGiftUpgradePreview(ctx context.Context, giftID int64) (*types.GiftUpgradePreview, error)` | GetGiftUpgradePreview returns the attributes a gift may receive when upgraded, and the prices of the upgrade tiers. |
| `GetGiftValue` | `GetGiftValue(ctx context.Context, slug string) (*tg.PaymentsUniqueStarGiftValueInfo, error)` |  |
| `GetGiftWithdrawalURL` | `GetGiftWithdrawalURL(ctx context.Context, gift tg.InputSavedStarGiftClass, password string) (string, error)` |  |
| `GetGiftsForCrafting` | `GetGiftsForCrafting(ctx context.Context, giftID int64, offset string, limit int32) ([]*types.Gift, string, error)` | GetGiftsForCrafting returns the upgraded gifts of the logged-in user that can craft a gift, fetching as many pages as needed to reach the limit (0 returns every gift). |
| `GetGiveawayInfo` | `GetGiveawayInfo(ctx context.Context, chatID int64, messageID int32) (tg.GiveawayInfoClass, error)` | GetGiveawayInfo returns participation or result information about a giveaway message. |
| `GetPaymentForm` | `GetPaymentForm(ctx context.Context, chatID int64, messageID int32, opts ...*GetPaymentFormOption) (*types.PaymentForm, error)` | GetPaymentForm retrieves the payment form for an invoice message in the specified chat. |
| `GetPaymentReceipt` | `GetPaymentReceipt(ctx context.Context, chatID int64, messageID int32) (tg.PaymentReceiptClass, error)` | GetPaymentReceipt fetches the receipt for a paid invoice message. |
| `GetPremiumGiftCodeOptions` | `GetPremiumGiftCodeOptions(ctx context.Context, boostPeer int64) ([]*tg.PremiumGiftCodeOption, error)` | GetPremiumGiftCodeOptions returns purchasable Premium-gift-code packages (for gifting or boosting boostPeer). |
| `GetResaleGifts` | `GetResaleGifts(ctx context.Context, giftID int64, opts ...*params.GetGifts) (*tg.PaymentsResaleStarGifts, error)` |  |
| `GetSavedGiftByID` | `GetSavedGiftByID(ctx context.Context, gifts ...tg.InputSavedStarGiftClass) (*tg.PaymentsSavedStarGifts, error)` |  |
| `GetSavedGifts` | `GetSavedGifts(ctx context.Context, peerID int64, opts ...*params.GetGifts) (*tg.PaymentsSavedStarGifts, error)` |  |
| `GetSavedPaymentInfo` | `GetSavedPaymentInfo(ctx context.Context) (*tg.PaymentsSavedInfo, error)` | GetSavedPaymentInfo returns the saved shipping info and whether payment credentials are stored. |
| `GetStarGiftCatalog` | `GetStarGiftCatalog(ctx context.Context, hash int32) (tg.StarGiftsClass, error)` |  |
| `GetStarGiftOptions` | `GetStarGiftOptions(ctx context.Context) ([]*types.Gift, error)` |  |
| `GetStarGiftUpgradeOptions` | `GetStarGiftUpgradeOptions(ctx context.Context, giftID int64) (*tg.PaymentsStarGiftUpgradeAttributes, error)` |  |
| `GetStarsBalance` | `GetStarsBalance(ctx context.Context, chatID int64) (int64, error)` | GetStarsBalance returns the Telegram Stars balance for the specified peer. |
| `GetStarsGiveawayOptions` | `GetStarsGiveawayOptions(ctx context.Context) ([]*tg.StarsGiveawayOption, error)` | GetStarsGiveawayOptions returns the available Stars-giveaway boost packages for channels. |
| `GetStarsRevenueAdsAccountURL` | `GetStarsRevenueAdsAccountURL(ctx context.Context, chatID int64) (string, error)` | GetStarsRevenueAdsAccountURL returns the ad-platform account URL connected to a channel's Stars revenue. |
| `GetStarsRevenueStats` | `GetStarsRevenueStats(ctx context.Context, chatID int64, dark bool) (*tg.PaymentsStarsRevenueStats, error)` | GetStarsRevenueStats returns the Stars revenue statistics of a chat owned by the logged-in user. |
| `GetStarsSubscriptions` | `GetStarsSubscriptions(ctx context.Context, offset string, missingBalance bool) (*StarsSubscriptions, error)` | GetStarsSubscriptions lists the logged-in user's Stars subscriptions; missingBalance true lists only subscriptions the balance can no longer cover. |
| `GetStarsTopupOptions` | `GetStarsTopupOptions(ctx context.Context) ([]*tg.StarsTopupOption, error)` | GetStarsTopupOptions returns the available Telegram Stars top-up packages. |
| `GetStarsTransactions` | `GetStarsTransactions(ctx context.Context, chatID int64, inbound, outbound bool, offset string, limit int32, opts ...*params.GetStarsTransactionsOption) (*types.StarsStatus, error)` | GetStarsTransactions retrieves a paginated list of Telegram Stars transactions for the specified peer (user, bot, or channel). |
| `GetStarsTransactionsByID` | `GetStarsTransactionsByID(ctx context.Context, ids []*tg.InputStarsTransaction) ([]*tg.StarsTransaction, error)` | GetStarsTransactionsByID fetches specific Stars transactions of the logged-in user by identifier. |
| `GetSuggestedStarRefs` | `GetSuggestedStarRefs(ctx context.Context, peerID int64, orderByRevenue bool, offset string, limit int32) (*SuggestedStarRefBots, error)` | GetSuggestedStarRefs lists affiliate programs worth joining, ordered by revenue or by recency. |
| `GetTONBalance` | `GetTONBalance(ctx context.Context) (int64, error)` | GetTONBalance returns the logged-in user's TON balance, in whole TON. |
| `GetUniqueGift` | `GetUniqueGift(ctx context.Context, slug string) (*tg.PaymentsUniqueStarGift, error)` |  |
| `GiftPremiumWithStars` | `GiftPremiumWithStars(ctx context.Context, userID int64, months int32, text string, opts ...*params.GiftPremium) (*types.Message, error)` | GiftPremiumWithStars buys a Telegram Premium subscription of months months for another user, paid in Telegram Stars, and returns the sent gift message. |
| `HideGift` | `HideGift(ctx context.Context, gift tg.InputSavedStarGiftClass) (error)` |  |
| `IncreaseGiftAuctionBid` | `IncreaseGiftAuctionBid(ctx context.Context, giftID int64, starCount int64) (error)` | IncreaseGiftAuctionBid raises the caller's earlier bid on a gift auction to starCount Stars. |
| `LaunchPrepaidGiveaway` | `LaunchPrepaidGiveaway(ctx context.Context, chatID int64, giveawayID int64, purpose tg.InputStorePaymentPurposeClass) (error)` | LaunchPrepaidGiveaway launches a previously prepaid giveaway in a chat, using the giveaway identifier from the purchase receipt. |
| `PayMessage` | `PayMessage(ctx context.Context, chatID int64, messageID int32, opts ...*params.Pay) (*types.Message, error)` | PayMessage runs the interactive checkout for an invoice message: fetch the payment form, validate the caller's order information when supplied, and submit the chosen credential. |
| `PinGifts` | `PinGifts(ctx context.Context, gifts []tg.InputSavedStarGiftClass, peerID int64) (error)` |  |
| `PlaceGiftAuctionBid` | `PlaceGiftAuctionBid(ctx context.Context, giftID int64, starCount int64, recipientID int64, message string, isPrivate bool) (error)` | PlaceGiftAuctionBid places a bid of starCount Stars on a gift that is being auctioned. |
| `PrepayGiftUpgrade` | `PrepayGiftUpgrade(ctx context.Context, peerID int64, hash string) (*types.Message, error)` |  |
| `RefundStarsCharge` | `RefundStarsCharge(ctx context.Context, userID int64, chargeID string) (error)` | RefundStarsCharge refunds a Telegram Stars charge. |
| `ReorderGiftCollections` | `ReorderGiftCollections(ctx context.Context, chatID int64, order []int32) (error)` | ReorderGiftCollections changes the display order of a profile's gift collections. |
| `ResolveGiftOffer` | `ResolveGiftOffer(ctx context.Context, messageID int32, accept bool) (*types.Message, error)` |  |
| `ResolveStarGiftOffer` | `ResolveStarGiftOffer(ctx context.Context, offerMessageID int32, decline bool) (*types.Message, error)` | ResolveStarGiftOffer accepts or declines a star-gift purchase offer message and returns the updated message. |
| `SearchGiftsForResale` | `SearchGiftsForResale(ctx context.Context, giftID int64, opts ...*SearchGiftsForResaleOption) ([]*types.Gift, string, error)` | SearchGiftsForResale returns the upgraded gifts of a regular gift that are on sale, fetching as many pages as needed to reach the limit (0 returns every gift). |
| `SendGift` | `SendGift(ctx context.Context, userID int64, giftID int64, message string, opts ...*params.GiftSend) (*types.Message, error)` |  |
| `SendGiftOffer` | `SendGiftOffer(ctx context.Context, peerID int64, slug string, price int64, duration int32) (*types.Message, error)` |  |
| `SendInvoice` | `SendInvoice(ctx context.Context, chatID int64, invoice *tg.InputMediaInvoice, caption string, opts ...*params.SendMessage) (*types.Message, error)` | SendInvoice sends an invoice to a chat and returns the invoice message. |
| `SendPaymentForm` | `SendPaymentForm(ctx context.Context, formID int64, chatID int64, messageID int32, creds tg.InputPaymentCredentialsClass, opts ...*SendPaymentFormOption) (tg.PaymentResultClass, error)` | SendPaymentForm submits payment credentials for a previously retrieved payment form. |
| `SetGiftChatNotifications` | `SetGiftChatNotifications(ctx context.Context, chatID int64, enabled bool) (error)` | SetGiftChatNotifications enables or disable notifications about new gifts in a chat. |
| `SetGiftResalePrice` | `SetGiftResalePrice(ctx context.Context, gift tg.InputSavedStarGiftClass, stars int64) (error)` |  |
| `ShowGift` | `ShowGift(ctx context.Context, gift tg.InputSavedStarGiftClass) (error)` |  |
| `TransferGift` | `TransferGift(ctx context.Context, gift tg.InputSavedStarGiftClass, recipientID int64) (*types.Message, error)` |  |
| `UpdateGiftCollection` | `UpdateGiftCollection(ctx context.Context, chatID int64, collectionID int32, title string, remove, add, order []tg.InputSavedStarGiftClass) (*tg.StarGiftCollection, error)` | UpdateGiftCollection edits a gift collection: renames it (title), removes or adds gifts, or reorders its gifts. |
| `UpgradeGift` | `UpgradeGift(ctx context.Context, gift tg.InputSavedStarGiftClass, keepOriginalDetails bool) (*types.Message, error)` |  |
| `ValidateRequestedInfo` | `ValidateRequestedInfo(ctx context.Context, invoice tg.InputInvoiceClass, info *tg.PaymentRequestedInfo, save bool) (*tg.PaymentsValidatedRequestedInfo, error)` | ValidateRequestedInfo validates shipping information for an invoice and returns the available shipping options; save stores the info for reuse. |
| `WithdrawStarsRevenue` | `WithdrawStarsRevenue(ctx context.Context, chatID int64, amount int64, password string) (string, error)` | WithdrawStarsRevenue opens a withdrawal URL for the Stars balance of a chat owned by the logged-in user. |

### Phone

calls and live streams — `*PhoneMethods`

| Operation | Signature | Purpose |
|---|---|---|
| `CreateCall` | `CreateCall(ctx context.Context, peer int64, rtmp ...bool) (tg.PhoneCallClass, error)` | CreateCall creates a group call in the specified peer chat. |
| `GetActiveCall` | `GetActiveCall(ctx context.Context, chatID int64) (tg.InputGroupCallClass, error)` | GetActiveCall retrieves the currently active group call for the given chat or channel. |
| `GetCallMembers` | `GetCallMembers(ctx context.Context, chatID int64, limit int) ([]*types.GroupCallMember, error)` | GetCallMembers returns the participants of the active group call or live stream of a chat, fetching as many pages as needed to reach the limit (0 returns every participant). |
| `NewBroadcastStream` | `NewBroadcastStream(chatID int64, cfg ...*BroadcastConfig) (*BroadcastStream, error)` | NewBroadcastStream creates a new BroadcastStream for the specified chat. |
| `NewCallReader` | `NewCallReader(ctx context.Context, chatID int64) (*CallReader, error)` | NewCallReader creates a CallReader for the active group call in the specified chat, fetching available stream channels automatically. |

### Premium

boosts and premium — `*PremiumMethods`

| Operation | Signature | Purpose |
|---|---|---|
| `ApplyBoost` | `ApplyBoost(ctx context.Context, chatID int64, opts ...*ApplyBoostOption) ([]*tg.MyBoost, error)` | ApplyBoost applies one or more Telegram Premium boosts to the specified chat. |
| `GetBoostsStatus` | `GetBoostsStatus(ctx context.Context, chatID int64) (*tg.PremiumBoostsStatus, error)` | GetBoostsStatus retrieves the boost status for the specified chat, including the current boost level and how many more boosts are needed for the next level. |
| `GetChatBoosts` | `GetChatBoosts(ctx context.Context, chatID int64, offset string, limit int, giftsOnly bool) (*ChatBoosts, error)` | GetChatBoosts lists the boosts applied to a chat, most recent first. |
| `GetMyBoosts` | `GetMyBoosts(ctx context.Context, opts ...*GetBoostsOption) ([]*tg.MyBoost, error)` | GetMyBoosts retrieves all active boosts applied by the current user across all chats. |
| `GetUserBoosts` | `GetUserBoosts(ctx context.Context, chatID, userID int64) ([]*tg.Boost, error)` | GetUserBoosts lists the boosts a specific user has applied to a chat. |

### SecretChat

end-to-end secret chats (mtgo extension) — `*SecretChatMethods`

| Operation | Signature | Purpose |
|---|---|---|
| `AcceptSecretChat` | `AcceptSecretChat(ctx context.Context, chatID int32) (*SecretChat, error)` |  |
| `DecryptSecretFile` | `DecryptSecretFile(ctx context.Context, file *tg.EncryptedFile, fileKey, fileIV []byte) ([]byte, error)` |  |
| `DecryptSecretMessage` | `DecryptSecretMessage(chatID int32, ciphertext []byte) (*e2e.DecryptedMessageLayer, error)` |  |
| `DiscardSecretChat` | `DiscardSecretChat(ctx context.Context, chatID int32, deleteHistory bool) (error)` |  |
| `GetSecretChat` | `GetSecretChat(chatID int32) (*SecretChat, bool)` |  |
| `OnSecretChatRequest` | `OnSecretChatRequest(handler SecretChatRequestHandler)` |  |
| `OnSecretMessage` | `OnSecretMessage(handler SecretMessageHandler)` |  |
| `RequestSecretChat` | `RequestSecretChat(ctx context.Context, userID tg.InputUserClass) (*SecretChat, error)` |  |
| `SecretChatVisualization` | `SecretChatVisualization(chatID int32) ([]string)` |  |
| `SendLayerNotification` | `SendLayerNotification(ctx context.Context, chatID int32) (error)` |  |
| `SendSecretFile` | `SendSecretFile(ctx context.Context, chatID int32, reader io.Reader, fileName string, fileSize int64, opts *SecretFileOptions) (error)` |  |
| `SendSecretMessage` | `SendSecretMessage(ctx context.Context, chatID int32, text string) (int64, error)` |  |

### Sticker

stickers and custom emoji — `*StickerMethods`

| Operation | Signature | Purpose |
|---|---|---|
| `AddStickerToSet` | `AddStickerToSet(ctx context.Context, set tg.InputStickerSetClass, sticker *tg.InputStickerSetItem) (*tg.MessagesStickerSet, error)` | AddStickerToSet appends a sticker to an existing set owned by the logged-in user and returns the updated set. |
| `ChangeSticker` | `ChangeSticker(ctx context.Context, sticker *tg.InputDocument, emoji, keywords string) (*tg.MessagesStickerSet, error)` | ChangeSticker updates the emoji list and search keywords of a sticker and returns the updated set. |
| `ChangeStickerPosition` | `ChangeStickerPosition(ctx context.Context, sticker *tg.InputDocument, position int32) (*tg.MessagesStickerSet, error)` | ChangeStickerPosition moves a sticker within its set and returns the updated set. |
| `CheckStickerSetShortName` | `CheckStickerSetShortName(ctx context.Context, shortName string) (bool, error)` | CheckStickerSetShortName reports whether the short name is available for a new sticker set. |
| `ClearRecentStickers` | `ClearRecentStickers(ctx context.Context, attached bool) (error)` | ClearRecentStickers clears the recent-stickers list; attached true clears the attached-stickers list. |
| `CreateStickerSet` | `CreateStickerSet(ctx context.Context, userID int64, title, shortName string, stickers []*tg.InputStickerSetItem, opts ...*CreateStickerSetOption) (*tg.MessagesStickerSet, error)` | CreateStickerSet creates a new sticker set owned by the given user (0 means the logged-in user) from already-uploaded documents. |
| `DeleteStickerSet` | `DeleteStickerSet(ctx context.Context, set tg.InputStickerSetClass) (error)` | DeleteStickerSet permanently deletes a sticker set owned by the logged-in user. |
| `FavoriteSticker` | `FavoriteSticker(ctx context.Context, document *tg.InputDocument) (error)` | FavoriteSticker adds a sticker to the logged-in user's favorites. |
| `GetAllStickerSets` | `GetAllStickerSets(ctx context.Context, hash int64) ([]*tg.StickerSet, error)` | GetAllStickerSets returns every installed sticker set. |
| `GetAttachedStickers` | `GetAttachedStickers(ctx context.Context, media tg.InputStickeredMediaClass) ([]tg.StickerSetCoveredClass, error)` | GetAttachedStickers returns the sticker sets attached to a photo or a document: the dice sets, animated emoji, animated profile photos, and similar sticker-backed media. |
| `GetCustomEmojiStickers` | `GetCustomEmojiStickers(ctx context.Context, customEmojiIDs []string) ([]*types.Sticker, error)` | GetCustomEmojiStickers returns sticker metadata for the given custom emoji document identifiers. |
| `GetFavoriteStickers` | `GetFavoriteStickers(ctx context.Context) ([]*types.Sticker, error)` | GetFavoriteStickers returns the stickers the logged-in user marked as favorites. |
| `GetFeaturedStickerSets` | `GetFeaturedStickerSets(ctx context.Context, hash int64) ([]tg.StickerSetCoveredClass, error)` | GetFeaturedStickerSets returns the sticker sets featured by Telegram, with cover stickers for previews. |
| `GetOwnedStickerSets` | `GetOwnedStickerSets(ctx context.Context, offsetStickerSetID int64, limit int32) ([]tg.StickerSetCoveredClass, int32, error)` | GetOwnedStickerSets returns the sticker sets installed by the logged-in user, fetching as many pages as needed to reach the limit (0 returns every installed set). |
| `GetRecentStickers` | `GetRecentStickers(ctx context.Context, attached bool, hash int64) ([]*types.Sticker, error)` | GetRecentStickers returns the stickers recently used by the logged-in user; attached true lists recently used attached stickers instead. |
| `GetSavedGIFs` | `GetSavedGIFs(ctx context.Context, hash int64) ([]*tg.Document, error)` | GetSavedGIFs returns the GIFs saved by the logged-in user. |
| `GetStickerSet` | `GetStickerSet(ctx context.Context, set tg.InputStickerSetClass, hash int32) (*tg.MessagesStickerSet, error)` | GetStickerSet fetches one sticker set with all of its stickers and emoji packs. |
| `InstallStickerSet` | `InstallStickerSet(ctx context.Context, set tg.InputStickerSetClass, archive bool) (error)` | InstallStickerSet installs a sticker set for the logged-in user. |
| `RemoveSavedGIF` | `RemoveSavedGIF(ctx context.Context, document *tg.InputDocument) (error)` | RemoveSavedGIF removes a GIF from the logged-in user's saved GIFs. |
| `RemoveStickerFromSet` | `RemoveStickerFromSet(ctx context.Context, sticker *tg.InputDocument) (*tg.MessagesStickerSet, error)` | RemoveStickerFromSet removes a sticker from the set that contains it and returns the updated set. |
| `RenameStickerSet` | `RenameStickerSet(ctx context.Context, set tg.InputStickerSetClass, title string) (*tg.MessagesStickerSet, error)` | RenameStickerSet changes a sticker set's title and returns the updated set. |
| `ReorderInstalledStickerSets` | `ReorderInstalledStickerSets(ctx context.Context, kind StickerSetKind, stickerSetIDs []int64) (error)` | ReorderInstalledStickerSets changes the display order of the installed sticker sets of one kind; stickerSetIDs lists the set IDs in the new order. |
| `ReplaceSticker` | `ReplaceSticker(ctx context.Context, sticker *tg.InputDocument, newSticker *tg.InputStickerSetItem) (*tg.MessagesStickerSet, error)` | ReplaceSticker replaces a sticker's document in place and returns the updated set. |
| `SaveGIF` | `SaveGIF(ctx context.Context, document *tg.InputDocument) (error)` | SaveGIF saves a GIF for the logged-in user. |
| `SaveRecentSticker` | `SaveRecentSticker(ctx context.Context, document *tg.InputDocument, attached, unsave bool) (error)` | SaveRecentSticker adds a sticker to the recent list, or removes it when unsave is true; attached targets the attached-stickers list. |
| `SearchStickerSets` | `SearchStickerSets(ctx context.Context, query string, excludeFeatured bool, hash int64) ([]tg.StickerSetCoveredClass, error)` | SearchStickerSets searches installed and featured sticker sets by title or short name. |
| `SearchStickers` | `SearchStickers(ctx context.Context, emoticon string, hash int64) ([]*types.Sticker, error)` | SearchStickers returns stickers matching an emoji, such as "😀". |
| `SearchStickersByEmoji` | `SearchStickersByEmoji(ctx context.Context, emojis []string, opts ...*SearchStickersByEmojiOption) ([]*types.Sticker, error)` | SearchStickersByEmoji searches the stickers of public sticker sets that correspond to any of the given emoji, such as "😀", fetching as many pages as needed to reach the limit (0 returns every sticker). |
| `SetCustomEmojiStickerSetThumbnail` | `SetCustomEmojiStickerSetThumbnail(ctx context.Context, set tg.InputStickerSetClass, customEmojiDocumentID int64) (*tg.MessagesStickerSet, error)` | SetCustomEmojiStickerSetThumbnail sets the thumbnail of a custom emoji sticker set to the given custom emoji document; 0 removes the thumbnail. |
| `SetStickerEmojiList` | `SetStickerEmojiList(ctx context.Context, sticker *tg.InputDocument, emojiList []string) (*tg.MessagesStickerSet, error)` | SetStickerEmojiList replaces the emoji a sticker is found by; they are passed as a list and stored as one string. |
| `SetStickerKeywords` | `SetStickerKeywords(ctx context.Context, sticker *tg.InputDocument, keywords []string) (*tg.MessagesStickerSet, error)` | SetStickerKeywords replaces the search keywords of a sticker with the given comma-separated list. |
| `SetStickerMaskPosition` | `SetStickerMaskPosition(ctx context.Context, sticker *tg.InputDocument, n int32, x, y, zoom float64) (*tg.MessagesStickerSet, error)` | SetStickerMaskPosition moves a mask sticker on the face: n selects the point (1 eyes, 2 mouth, 3 forehead...), and x, y, zoom position and scale it there. |
| `SetStickerSetThumbnail` | `SetStickerSetThumbnail(ctx context.Context, set tg.InputStickerSetClass, thumb *tg.InputDocument) (*tg.MessagesStickerSet, error)` | SetStickerSetThumbnail sets the thumbnail document of a sticker set and returns the updated set. |
| `SuggestStickerSetShortName` | `SuggestStickerSetShortName(ctx context.Context, title string) (string, error)` | SuggestStickerSetShortName suggests an available short name derived from a sticker set title. |
| `UnfavoriteSticker` | `UnfavoriteSticker(ctx context.Context, document *tg.InputDocument) (error)` | UnfavoriteSticker removes a sticker from the logged-in user's favorites. |
| `UninstallStickerSet` | `UninstallStickerSet(ctx context.Context, set tg.InputStickerSetClass) (error)` | UninstallStickerSet removes a sticker set from the logged-in user's installed sets. |
| `UploadStickerFile` | `UploadStickerFile(ctx context.Context, file *InputFile, opts ...*UploadStickerFileOption) (*tg.InputStickerSetItem, error)` | UploadStickerFile uploads a local sticker file and returns the sticker set item that [StickerMethods.AddStickerToSet], [StickerMethods.CreateStickerSet], and [StickerMethods.ReplaceSticker] take. |

### Story

stories — `*StoryMethods`

| Operation | Signature | Purpose |
|---|---|---|
| `ActivateStealthMode` | `ActivateStealthMode(ctx context.Context, past, future bool) (error)` | ActivateStealthMode hides the logged-in user's story views from others: past hides views made during the last minutes, future hides upcoming views for a window. |
| `CopyStory` | `CopyStory(ctx context.Context, targetChatID, sourceChatID int64, storyID int32, opts ...*CopyStoryOption) (*types.Story, error)` | CopyStory posts the story storyID of sourceChatID again as a new story of targetChatID, optionally with a new caption, privacy, and lifetime. |
| `DeleteAlbum` | `DeleteAlbum(ctx context.Context, chatID, albumID int64) (bool, error)` | DeleteAlbum removes an album. |
| `DeleteStories` | `DeleteStories(ctx context.Context, chatID int64, storyIDs []int32) (error)` | DeleteStories removes one or more stories from the specified chat. |
| `EditStoryCaption` | `EditStoryCaption(ctx context.Context, chatID int64, storyID int32, caption string) (*types.Story, error)` | EditStoryCaption updates the caption of an existing story identified by storyID owned by chatID. |
| `EditStoryMedia` | `EditStoryMedia(ctx context.Context, chatID int64, storyID int32, media tg.InputMediaClass) (*types.Story, error)` | EditStoryMedia replaces the media content of an existing story identified by storyID owned by chatID. |
| `EditStoryPrivacy` | `EditStoryPrivacy(ctx context.Context, peerID int64, storyID int32, opts ...*params.EditPrivacy) (*types.Story, error)` | EditStoryPrivacy replaces the privacy rules of a story and returns the updated story. |
| `ExportStoryLink` | `ExportStoryLink(ctx context.Context, chatID int64, storyID int32) (string, error)` | ExportStoryLink returns the public t.me link of a story. |
| `ForwardStory` | `ForwardStory(ctx context.Context, targetChatID int64, sourceChatID int64, storyID int32) (*types.Message, error)` | ForwardStory forwards a story from sourceChatID to targetChatID. |
| `GetAlbumStories` | `GetAlbumStories(ctx context.Context, chatID, albumID int64, offset, limit int) ([]*types.Story, error)` | GetAlbumStories pages through the stories of one album. |
| `GetAlbums` | `GetAlbums(ctx context.Context, chatID, hash int64) ([]*tg.StoryAlbum, error)` | GetAlbums lists a peer's story albums; nil means nothing changed since the given hash. |
| `GetAllStories` | `GetAllStories(ctx context.Context, state string, next, hidden bool) (*StoriesFeed, error)` | GetAllStories returns the all-stories feed of the logged-in user's contacts. |
| `GetArchivedStories` | `GetArchivedStories(ctx context.Context, chatID int64, offsetID int32, limit int) ([]*types.Story, error)` | GetArchivedStories returns the expired stories a peer kept in its archive, fetching as many pages as needed to reach the limit (0 returns every archived story). |
| `GetChatStories` | `GetChatStories(ctx context.Context, chatID int64) ([]*types.Story, error)` | GetChatStories retrieves all active stories posted by the specified chat or peer. |
| `GetChatsToSendStories` | `GetChatsToSendStories(ctx context.Context) ([]*types.Chat, error)` | GetChatsToSendStories returns the chats where the logged-in user may post stories (own profile plus admin channels). |
| `GetPinnedStories` | `GetPinnedStories(ctx context.Context, chatID int64, offsetID int32, limit int) ([]*types.Story, error)` | GetPinnedStories returns the stories a peer pinned to the top of its profile, fetching as many pages as needed to reach the limit (0 returns every pinned story). |
| `GetRemainingStoryCount` | `GetRemainingStoryCount(ctx context.Context) (int32, error)` | GetRemainingStoryCount returns how many stories the logged-in user can still post today on their own profile. |
| `GetStories` | `GetStories(ctx context.Context, userID int64, storyIDs []int32) ([]*types.Story, error)` | GetStories retrieves one or more stories by ID from the specified user. |
| `GetStoryReactions` | `GetStoryReactions(ctx context.Context, chatID, storyID int64, reaction tg.ReactionClass, offset string, limit int, forwardsFirst bool) (*StoryReactionsPage, error)` | GetStoryReactions lists reactions to one story; pass a reaction to list only that reaction, and forwardsFirst to order forwards ahead. |
| `GetStoryViewers` | `GetStoryViewers(ctx context.Context, chatID, storyID int64, q string, justContacts, reactionsFirst, forwardsFirst bool, offset string, limit int) (*StoryViewersPage, error)` | GetStoryViewers lists the viewers of one story, fetching as many pages as needed to reach the limit (0 returns every viewer). |
| `GetStoryViews` | `GetStoryViews(ctx context.Context, chatID int64, storyIDs []int32) ([]*tg.StoryViews, error)` | GetStoryViews retrieves view statistics for the specified stories owned by chatID. |
| `PinChatStories` | `PinChatStories(ctx context.Context, chatID int64, storyIDs []int32, opts ...*PinChatStoriesOption) (error)` | PinChatStories pins the specified stories to the top of the chat's profile, or, with InList set, to the top of the current user's stories list. |
| `ReadChatStories` | `ReadChatStories(ctx context.Context, chatID int64, storyIDs []int32) (error)` | ReadChatStories marks the specified stories as read (increments their view count) for the given chat. |
| `ReadStories` | `ReadStories(ctx context.Context, peerID int64, maxStoryID int32) (error)` | ReadStories marks the stories of a peer as read up to the given story ID. |
| `ReportStory` | `ReportStory(ctx context.Context, chatID int64, storyIDs []int32, option []byte, message string) (error)` | ReportStory reports stories that violate the terms of service. |
| `SearchStories` | `SearchStories(ctx context.Context, hashtag string, opts ...*SearchStoriesOption) (*StoriesSearchResult, error)` | SearchStories finds public stories by hashtag, optionally narrowed by a media area and a peer. |
| `SendStory` | `SendStory(ctx context.Context, chatID int64, media tg.InputMediaClass, opts ...*SendStoryOption) (*types.Story, error)` | SendStory posts a new story to the specified peer's story feed. |
| `SendStoryReaction` | `SendStoryReaction(ctx context.Context, peerID int64, storyID int32, opts ...*params.React) (error)` | SendStoryReaction reacts to a story with an emoji. |
| `StartLiveStory` | `StartLiveStory(ctx context.Context, chatID int64, opts ...*StartLiveStoryOption) (*types.Story, error)` | StartLiveStory starts a live story on the peer's feed, returning the created story. |
| `ToggleAllStoriesHidden` | `ToggleAllStoriesHidden(ctx context.Context, hidden bool) (error)` | ToggleAllStoriesHidden hides (or unhides) every contact's stories from the logged-in user's main feed. |
| `ToggleStoriesHidden` | `ToggleStoriesHidden(ctx context.Context, chatID int64, hidden bool) (error)` | ToggleStoriesHidden hides (or unhides) a peer's stories from the logged-in user's main feed. |
| `UnpinChatStories` | `UnpinChatStories(ctx context.Context, chatID int64, storyIDs []int32) (error)` | UnpinChatStories unpins the specified stories from the current user's stories list, where they were pinned with [StoryMethods.PinChatStories] and InList set. |
| `UpdateAlbum` | `UpdateAlbum(ctx context.Context, chatID, albumID int64, opts ...*UpdateAlbumOption) (*tg.StoryAlbum, error)` | UpdateAlbum renames an album and/or rewrites its story membership (add, delete, full reorder) in one call, returning the updated album. |

### User

user-profile operations — `*UserMethods`

| Operation | Signature | Purpose |
|---|---|---|
| `BlockUser` | `BlockUser(ctx context.Context, userID int64) (error)` | BlockUser blocks the specified user from interacting with the current account. |
| `CheckUsername` | `CheckUsername(ctx context.Context, chatID int64, username string) (bool, error)` | CheckUsername reports whether a username is free to be assigned: to the logged-in user when chatID is 0, otherwise to that channel or supergroup. |
| `DeleteProfilePhoto` | `DeleteProfilePhoto(ctx context.Context, photoID int64) (error)` | DeleteProfilePhoto deletes a profile photo by its ID. |
| `GetBlocked` | `GetBlocked(ctx context.Context, limit, offset int) (tg.BlockedClass, error)` | GetBlocked retrieves a paginated list of blocked users. |
| `GetBlockedMessageSenders` | `GetBlockedMessageSenders(ctx context.Context, myStoriesFrom bool, offset int, limit int) ([]*types.Chat, error)` | GetBlockedMessageSenders returns the blocked peers, most recently blocked first, fetching as many pages as needed to reach the limit (0 returns every blocked peer). |
| `GetChatAudios` | `GetChatAudios(ctx context.Context, chatID int64, limit int) ([]*types.Document, error)` | GetChatAudios returns the audio tracks of the saved music list of a user, newest first, fetching as many pages as needed to reach the limit (0 returns every track). |
| `GetCommonChats` | `GetCommonChats(ctx context.Context, userID int64, limit int) ([]*types.Chat, error)` | GetCommonChats retrieves the list of chats (groups, channels, supergroups) that the current user shares with the specified user. |
| `GetDefaultEmojiStatuses` | `GetDefaultEmojiStatuses(ctx context.Context) ([]*types.EmojiStatus, error)` | GetDefaultEmojiStatuses returns the emoji statuses any user may set. |
| `GetMe` | `GetMe(ctx context.Context) (*types.User, error)` | GetMe retrieves the currently authenticated user's full information. |
| `GetProfilePhotos` | `GetProfilePhotos(ctx context.Context, userID int64, opts ...*GetProfilePhotosOption) ([]*types.ChatPhoto, error)` | GetProfilePhotos returns the profile photos of a user, basic group or channel, newest first, fetching as many pages as needed to reach the limit of opts (0 returns every photo). |
| `GetProfilePhotosCount` | `GetProfilePhotosCount(ctx context.Context, userID int64) (int32, error)` | GetProfilePhotosCount returns how many photos a user's or a channel's profile photo gallery contains. |
| `GetSavedMusic` | `GetSavedMusic(ctx context.Context, userID int64, offset int32, limit int32) ([]tg.DocumentClass, int32, error)` | GetSavedMusic returns the tracks of the saved music list of a user, newest first, fetching as many pages as needed to reach the limit (0 returns every track). |
| `GetSavedMusicCount` | `GetSavedMusicCount(ctx context.Context, userID int64) (int32, error)` | GetSavedMusicCount returns how many audio files a user's profile shows. |
| `GetUser` | `GetUser(ctx context.Context, userID int64) (*types.User, error)` | GetUser retrieves full information about a single user by their ID. |
| `GetUsers` | `GetUsers(ctx context.Context, userIDs []int64) ([]*types.User, error)` | GetUsers retrieves full user information for each of the provided user IDs. |
| `ReorderActiveUsernames` | `ReorderActiveUsernames(ctx context.Context, order []string) (error)` | ReorderActiveUsernames changes the display order of the logged-in user's active usernames. |
| `SetBio` | `SetBio(ctx context.Context, bio string) (error)` | SetBio updates the current user's bio/about text. |
| `SetBirthday` | `SetBirthday(ctx context.Context, month, day, year int32) (error)` | SetBirthday sets the logged-in user's birthday shown to contacts. |
| `SetEmojiStatus` | `SetEmojiStatus(ctx context.Context, customEmojiID int64, until int32) (error)` | SetEmojiStatus sets the custom emoji displayed next to the logged-in user's name. |
| `SetPersonalChannel` | `SetPersonalChannel(ctx context.Context, channelID int64) (error)` | SetPersonalChannel links a channel to the logged-in user's profile as their personal channel; channelID 0 removes the link. |
| `SetProfileAccentColor` | `SetProfileAccentColor(ctx context.Context, profileAccentColorID int32, backgroundCustomEmojiID int64) (error)` | SetProfileAccentColor sets the accent color palette and background emoji shown next to the logged-in user's name. |
| `SetProfilePhoto` | `SetProfilePhoto(ctx context.Context, photo tg.InputFileClass) (error)` | SetProfilePhoto uploads and sets a new profile photo for the current user. |
| `SetUpgradedGiftColors` | `SetUpgradedGiftColors(ctx context.Context, upgradedGiftColorsID int64) (error)` | SetUpgradedGiftColors colors the logged-in user's name with the color scheme of an upgraded gift they own or host. |
| `SetUsername` | `SetUsername(ctx context.Context, username string) (error)` | SetUsername updates the current user's username. |
| `SuggestBirthday` | `SuggestBirthday(ctx context.Context, userID int64, birthday types.Birthday) (error)` | SuggestBirthday suggests a birthday to a user. |
| `ToggleUsername` | `ToggleUsername(ctx context.Context, username string, active bool) (error)` | ToggleUsername activates or deactivates one of the logged-in user's usernames. |
| `UnblockUser` | `UnblockUser(ctx context.Context, userID int64) (error)` | UnblockUser removes the specified user from the blocked list, allowing them to interact with the current account again. |
| `UpdateProfile` | `UpdateProfile(ctx context.Context, firstName, lastName, bio string) (*types.User, error)` | UpdateProfile updates the current user's first name, last name, and bio. |
| `UpdateStatus` | `UpdateStatus(ctx context.Context, offline bool) (error)` |  |

### Utility

dialogs, peers, files, config — `*UtilityMethods`

| Operation | Signature | Purpose |
|---|---|---|
| `CachePeer` | `CachePeer(id int64, peer tg.InputPeerClass)` | CachePeer stores an InputPeer in the peer cache under the given numeric ID, canonicalizing the key and preserving known access hashes. |
| `Download` | `Download(ctx context.Context, input any, fileName string, progress params.ProgressFunc) (string, error)` | Download downloads media from a message or media object to a file and returns the absolute file path. |
| `DownloadBytes` | `DownloadBytes(ctx context.Context, input any, progress params.ProgressFunc) ([]byte, error)` | DownloadBytes downloads media from a message or media object into memory and returns the raw bytes. |
| `DownloadFile` | `DownloadFile(ctx context.Context, location tg.InputFileLocationClass, fileSize int64, opts *params.Download) ([]byte, error)` | DownloadFile downloads a file from the given location into memory and returns its contents as a byte slice. |
| `DownloadToFile` | `DownloadToFile(ctx context.Context, location tg.InputFileLocationClass, filePath string, fileSize int64, opts *params.Download) (error)` | DownloadToFile downloads a file from the given location and writes it directly to disk at filePath. |
| `GetAppConfig` | `GetAppConfig(ctx context.Context, hash int32) (*tg.HelpAppConfig, error)` | GetAppConfig returns the server-side application configuration used for feature flags and UI limits. |
| `GetDialogs` | `GetDialogs(ctx context.Context, limit int, offsetDate int32, opts ...*params.GetDialogs) ([]*types.Chat, error)` | GetDialogs retrieves the chats of the user's dialog list, most recent first, fetching as many pages as needed to reach the limit (0 returns every dialog). |
| `ResolvePeer` | `ResolvePeer(ctx context.Context, peerID any) (tg.InputPeerClass, error)` | ResolvePeer resolves a ChatRef (ID, username, or InputPeer) into an InputPeerClass suitable for use in API calls. |
| `ResolvePeerCache` | `ResolvePeerCache(id int64) (tg.InputPeerClass, error)` | ResolvePeerCache looks up a previously cached InputPeer by its numeric ID. |
| `ResolvePhone` | `ResolvePhone(ctx context.Context, phone string) (tg.InputPeerClass, error)` | ResolvePhone resolves a phone number to an [tg.InputPeerClass]. |
| `ResolveUsername` | `ResolveUsername(ctx context.Context, username string) (tg.InputPeerClass, error)` | ResolveUsername resolves a Telegram username (with or without the leading "@") to an [tg.InputPeerClass]. |
| `StreamFile` | `StreamFile(ctx context.Context, location tg.InputFileLocationClass, fileSize int64, opts *params.Download) (_, error)` | StreamFile downloads a file in chunks and delivers them over the returned read-only channel. |
| `UploadFile` | `UploadFile(ctx context.Context, reader io.Reader, fileName string, fileSize int64, opts *UploadOptions) (*UploadResult, error)` | UploadFile uploads a file to Telegram servers by splitting it into parts and sending them concurrently. |

### Wallet

TON wallet — `*WalletMethods`

| Operation | Signature | Purpose |
|---|---|---|
| `CreateWallet` | `CreateWallet(ctx context.Context, userID int64) (*types.UserTonWalletAddress, error)` | CreateWallet creates a wallet for a user who has none yet, and returns its address. |
| `DeleteWallet` | `DeleteWallet(ctx context.Context, password string) (*types.TonWalletState, error)` | DeleteWallet deletes the wallet of the logged-in user, replacing it with an empty one, and returns the new state of the wallet. |
| `DisableBackup` | `DisableBackup(ctx context.Context, password string, newPublicKey []byte, proof *tg.WalletOwnershipProof) (*tg.WalletState, error)` | DisableBackup turns off distributed wallet backup. |
| `EnableBackup` | `EnableBackup(ctx context.Context, parts [][]byte, newPublicKey []byte, proof *tg.WalletOwnershipProof) (*tg.WalletState, error)` | EnableBackup turns on distributed wallet backup with the caller-encrypted shares; newPublicKey and proof re-bind the backup when rotating keys. |
| `ExportSecretPhrase` | `ExportSecretPhrase(ctx context.Context, password string) (*tg.WalletSecretPhraseParts, error)` | ExportSecretPhrase begins exporting the wallet's recovery phrase. |
| `FetchEncryptedSecretPhrasePart` | `FetchEncryptedSecretPhrasePart(ctx context.Context, token string, publicKey []byte) (*tg.WalletEncryptedSecretPhrasePart, error)` | FetchEncryptedSecretPhrasePart fetches one encrypted share of the recovery phrase from its holder DC, sealed to publicKey. |
| `GetBackupHolderDcs` | `GetBackupHolderDcs(ctx context.Context) ([]*tg.WalletHolderDC, error)` | GetBackupHolderDcs lists the DCs holding encrypted wallet-backup shares. |
| `GetExistingWalletBalance` | `GetExistingWalletBalance(ctx context.Context) (*tg.WalletExistingBalance, error)` | GetExistingWalletBalance checks whether the logged-in user already owns a TON balance on an external wallet, returning the URL to import it. |
| `GetGaslessInfo` | `GetGaslessInfo(ctx context.Context) (tg.UpdatesClass, error)` | GetGaslessInfo fetches the current gasless-transfer parameters. |
| `GetProofChallenge` | `GetProofChallenge(ctx context.Context) (*tg.WalletProofChallenge, error)` | GetProofChallenge fetches the challenge to sign when a wallet operation demands proof of ownership. |
| `GetProofChallengeTyped` | `GetProofChallengeTyped(ctx context.Context) (*types.TonWalletOwnershipProofChallenge, error)` | GetProofChallengeTyped is [WalletMethods.GetProofChallenge] answering with a [types.TonWalletOwnershipProofChallenge]. |
| `GetWalletAddress` | `GetWalletAddress(ctx context.Context, address string) (*types.UserTonWalletAddress, error)` | GetWalletAddress returns the owner and the public key of the wallet with the given address in the TON blockchain. |
| `GetWalletNFTs` | `GetWalletNFTs(ctx context.Context, offset string, limit int) (*WalletNFTs, error)` | GetWalletNFTs lists the NFTs held by the wallet. |
| `GetWalletStakeTransaction` | `GetWalletStakeTransaction(ctx context.Context, amount int64, stakeAll bool) (*tg.WalletStakingPrepared, error)` | GetWalletStakeTransaction prepares a transaction that stakes amount of the wallet's balance, in the smallest units of the Gram; stakeAll stakes the whole available balance, reserving funds for a future withdrawal, and ignores amount. |
| `GetWalletStakeTransactionTyped` | `GetWalletStakeTransactionTyped(ctx context.Context, amount int64, stakeAll bool) (*types.TonWalletStakingTransaction, error)` | GetWalletStakeTransactionTyped is [WalletMethods.GetWalletStakeTransaction] answering with a [types.TonWalletStakingTransaction]. |
| `GetWalletStakingInfo` | `GetWalletStakingInfo(ctx context.Context) (*tg.WalletStakingInfo, error)` | GetWalletStakingInfo returns the staking information of the logged-in user's wallet: whether staking is halted or closed to new deposits, the estimated annual rate as a fraction, the staked, immediately withdrawable, and pending amounts, and when the current staking round closes. |
| `GetWalletStakingInfoTyped` | `GetWalletStakingInfoTyped(ctx context.Context) (*types.TonWalletStakingInfo, error)` | GetWalletStakingInfoTyped is [WalletMethods.GetWalletStakingInfo] answering with a [types.TonWalletStakingInfo]. |
| `GetWalletState` | `GetWalletState(ctx context.Context) (*tg.WalletState, error)` | GetWalletState returns the TON wallet state of the logged-in user: address, balance, and backup capability. |
| `GetWalletStateTyped` | `GetWalletStateTyped(ctx context.Context) (*types.TonWalletState, error)` | GetWalletStateTyped is [WalletMethods.GetWalletState] answering with a [types.TonWalletState]. |
| `GetWalletTransactions` | `GetWalletTransactions(ctx context.Context, inbound, outbound bool, offset string, limit int) (*WalletTransactions, error)` | GetWalletTransactions lists the wallet's transaction history. |
| `GetWalletTransactionsByIDs` | `GetWalletTransactionsByIDs(ctx context.Context, ids []string) ([]*tg.WalletTransaction, error)` | GetWalletTransactionsByIDs fetches specific wallet transactions by their identifiers. |
| `GetWalletTransactionsByMessageHash` | `GetWalletTransactionsByMessageHash(ctx context.Context, hashes []string) ([]*tg.WalletTransaction, error)` | GetWalletTransactionsByMessageHash fetches wallet transactions referenced by external message hashes. |
| `GetWalletUnstakeTransaction` | `GetWalletUnstakeTransaction(ctx context.Context, amount int64, withdrawAll bool) (*tg.WalletStakingPrepared, error)` | GetWalletUnstakeTransaction prepares a transaction that withdraws amount of the staked balance, in the smallest units of the Gram; withdrawAll withdraws the entire staked balance and ignores amount. |
| `GetWalletUnstakeTransactionTyped` | `GetWalletUnstakeTransactionTyped(ctx context.Context, amount int64, withdrawAll bool) (*types.TonWalletStakingTransaction, error)` | GetWalletUnstakeTransactionTyped is [WalletMethods.GetWalletUnstakeTransaction] answering with a [types.TonWalletStakingTransaction]. |
| `GetWalletUserAddresses` | `GetWalletUserAddresses(ctx context.Context, userIDs []int64, addresses []string, force bool) ([]*tg.WalletUserAddress, error)` | GetWalletUserAddresses resolves wallet addresses for users, or users for addresses. |
| `GetWalletUserAddressesTyped` | `GetWalletUserAddressesTyped(ctx context.Context, userIDs []int64, addresses []string, force bool) ([]*types.UserTonWalletAddress, error)` | GetWalletUserAddressesTyped is [WalletMethods.GetWalletUserAddresses] answering with [types.UserTonWalletAddress] values, each carrying the user who owns the wallet. |
| `ReplaceWallet` | `ReplaceWallet(ctx context.Context, wallet tg.InputWalletReplacementClass, password string) (*tg.WalletState, error)` | ReplaceWallet replaces the wallet with a new one (for example when importing an external wallet). |
| `SendWalletTransfer` | `SendWalletTransfer(ctx context.Context, userID int64, dataNormal, dataGasless []byte) (error)` | SendWalletTransfer submits a signed TON transfer to the wallet. |
| `TonConnectClaimRequest` | `TonConnectClaimRequest(ctx context.Context, sessionID int64, msgID int32, appRequestID string, challengeAnswer []byte, declined bool) (error)` | TonConnectClaimRequest claims a dApp request for answering; declined rejects it instead. |
| `TonConnectCloseSession` | `TonConnectCloseSession(ctx context.Context, sessionID int64, body []byte) (error)` | TonConnectCloseSession closes a session, optionally sending a protocol goodbye body. |
| `TonConnectCreateSession` | `TonConnectCreateSession(ctx context.Context, dappClientID, manifestURL string) (*tg.TonConnectSession, error)` | TonConnectCreateSession opens a Ton Connect session for a dApp, identified by its client id and manifest URL. |
| `TonConnectGetPending` | `TonConnectGetPending(ctx context.Context, dappClientID string, sessionID int64) (*tg.WalletTonConnectPending, error)` | TonConnectGetPending lists pending dApp requests, optionally filtered by dApp or session. |
| `TonConnectGetSessions` | `TonConnectGetSessions(ctx context.Context) ([]*tg.TonConnectSession, error)` | TonConnectGetSessions lists the active Ton Connect sessions. |
| `TonConnectNextEventID` | `TonConnectNextEventID(ctx context.Context, sessionID int64) (*tg.TonConnectNextEventID, error)` | TonConnectNextEventID returns the next event id to observe for a session. |
| `TonConnectRegisterKey` | `TonConnectRegisterKey(ctx context.Context, sessionID int64, clientID string) (*tg.WalletTonConnectChallenge, error)` | TonConnectRegisterKey registers a signing key with a session; the returned challenge must be signed by that key for the connect result. |
| `TonConnectSubmitConnectResult` | `TonConnectSubmitConnectResult(ctx context.Context, sessionID int64, challengeAnswer, body []byte, traceID string, submitErr bool) (error)` | TonConnectSubmitConnectResult completes a connect with the signed challenge answer and the protocol body; submitErr reports a dApp-side failure instead. |
| `TonConnectSubmitResponse` | `TonConnectSubmitResponse(ctx context.Context, sessionID int64, msgID int32, body []byte, traceID string) (error)` | TonConnectSubmitResponse answers a claimed request with the protocol body. |

## Bound methods by type

Convenience forms are listed; each also has a `NameContext` form accepting a `context.Context`.

- **ActiveSession** (SessionBinder): Reset
- **CallbackQuery** (CallbackQueryBinder): Answer, AnswerAlert, AnswerURL, Delete, EditCaption, EditMedia, EditMessage, EditMessageCaption, EditMessageMedia, EditMessageReplyMarkup, EditMessageText, EditReplyMarkup, EditRich, Reply
- **Chat** (ChatBinder): AddMembers, Archive, BanMember, DC, DeletePhoto, ExportInviteLink, FullName, GetChat, GetEventLog, GetMember, GetMembers, Join, Leave, MarkUnread, MentionName, Mute, PromoteMember, RestrictMember, SetAdminTitle, SetDescription, SetPermissions, SetPhoto, SetProtectedContent, SetSlowMode, SetTTL, SetTitle, SetUsername, String, Unarchive, UnbanMember, Unmute, UnpinAll, UnpinAllMessages
- **ChatJoinRequest** (ChatJoinRequestBinder): Approve, Decline
- **Folder** (FolderBinder): Delete, Edit, ExcludeChat, IncludeChat, PinChat, RemoveChat, UpdateColor
- **Gift** (GiftBinder): Convert, Hide, Show, Transfer, Upgrade
- **InlineQuery** (InlineQueryBinder): Answer, AnswerArticle, AnswerArticles, AnswerDocument, AnswerDocuments, AnswerGame, AnswerPhoto, AnswerPhotos, AnswerResult, AnswerResults
- **Message** (MessageBinder): AcceptGiftPurchaseOffer, Answer, AnswerAnimation, AnswerAudio, AnswerCachedMedia, AnswerChecklist, AnswerContact, AnswerDice, AnswerDocument, AnswerGame, AnswerInlineBotResult, AnswerInvoice, AnswerLocation, AnswerMedia, AnswerMediaGroup, AnswerPaidMedia, AnswerPhoto, AnswerPoll, AnswerRich, AnswerSticker, AnswerVenue, AnswerVideo, AnswerVideoNote, AnswerVoice, Click, Copy, CopyMediaGroup, Delete, Download, DownloadTo, Edit, EditCaption, EditChecklist, EditLiveLocation, EditMedia, EditReplyMarkup, EditText, EditWidgetData, Forward, GetMediaGroup, Pay, Pin, React, Read, RejectGiftPurchaseOffer, Reply, ReplyAnimation, ReplyAudio, ReplyCachedMedia, ReplyChatAction, ReplyChecklist, ReplyContact, ReplyDice, ReplyDocument, ReplyGame, ReplyInlineBotResult, ReplyInvoice, ReplyLocation, ReplyMedia, ReplyMediaGroup, ReplyPaidMedia, ReplyPhoto, ReplyPoll, ReplyRich, ReplySticker, ReplyText, ReplyVenue, ReplyVideo, ReplyVideoNote, ReplyVoice, RetractVote, Send, SendMedia, SetTranslator, StopLiveLocation, String, Summarize, T, Unpin, View, Vote
- **PreCheckoutQuery** (PreCheckoutQueryBinder): Answer
- **SharedWidgetQuery** (WidgetQueryBinder): Answer
- **ShippingQuery** (ShippingQueryBinder): Answer
- **Story** (StoryBinder): Copy, Delete, Download, EditCaption, EditMedia, EditPrivacy, Forward, React, Read, Reply, ReplyAnimation, ReplyAudio, ReplyCachedMedia, ReplyMedia, ReplyMediaGroup, ReplyPhoto, ReplySticker, ReplyText, ReplyVideo, ReplyVideoNote, ReplyVoice, View
- **User** (UserBinder): Archive, Block, DC, FullName, GetCommonChats, Mention, MentionName, String, Unarchive, Unblock, Verification
- **WidgetQuery** (WidgetQueryBinder): Answer

## Option structs

Optional parameters live in `telegram/params` structs passed as trailing variadic arguments
(for example `&params.SendMessage{ReplyToMessageID: 42}`); there are no `With*` helpers.

```
AnswerCallback, AnswerInlineQueryOption, AnswerPreCheckout, AnswerShipping, BuyGift, ChatEventLogFilters, CopyMessage, DeleteMessages, Download, EditCaption, EditInlineOpts, EditMessage, EditPrivacy, Entity, EphemeralMessageParameters, ForwardMessages, GetChatAdminInviteLinks, GetChatEventLog, GetChatHistory, GetChatMembers, GetDialogs, GetForumTopics, GetGifts, GetPaymentFormOption, GetStarsTransactionsOption, GiftPremium, GiftPurchaseOffer, GiftSend, InlineQuery, KeyboardButton, Pay, PinMessage, ProgressInfo, React, SendAnimation, SendAudio, SendChecklist, SendContact, SendDice, SendDiceOption, SendDocument, SendGame, SendInlineBotResult, SendInlineBotResultOption, SendLocation, SendMediaGroup, SendMessage, SendPaidReactionOption, SendPaymentFormOption, SendPhoto, SendPoll, SendReactionOption, SendSticker, SendVenue, SendVideo, SendVideoNote, SendVoice, SendWidget, StoryCopy, StoryForward, WebView
```
