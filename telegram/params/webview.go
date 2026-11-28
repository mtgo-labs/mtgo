package params

import tl "github.com/mtgo-labs/mtgo/tg"

// WebView holds the shared options of the web app URL requests (GetMainWebApp,
// GetWebAppLinkURL, GetWebAppURL, and OpenWebApp). The zero value requests a
// default-size window on the client's own platform.
//
// Example:
//
//	opt := &params.WebView{
//	    StartParam: "checkout",
//	    Compact:    true,
//	}
//	url, err := client.OpenWebApp(ctx, chatID, botID, "", opt)
type WebView struct {
	// StartParam is passed to the web app when it is opened from a keyboard button.
	StartParam string
	// Platform overrides the platform reported to the bot (a types.ClientPlatform
	// value such as "android"); empty means the client's own.
	Platform string
	// Compact requests a minimal UI with few controls.
	Compact bool
	// Fullscreen requests fullscreen mode.
	Fullscreen bool
	// ThemeParams carries the theme colors of the client, as a DataJSON object.
	ThemeParams *tl.DataJSON
	// ReplyTo is the message the web app is opened from (OpenWebApp only).
	ReplyTo tl.InputReplyToClass
	// SendAs selects the peer to open the web app as (OpenWebApp only).
	SendAs tl.InputPeerClass
	// Silent suppresses the notification about the message the web app sends
	// on behalf of the user (OpenWebApp only).
	Silent bool
}
