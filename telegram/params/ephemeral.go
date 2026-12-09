package params

// EphemeralMessageParameters describes an ephemeral message to send instead
// of a regular one: it is shown to one user in place of a widget message
// their client renders live, and does not land in the chat history.
//
// Example:
//
//	client.SendMessage(ctx, chatID, "hi", &params.SendMessage{
//		Ephemeral: &params.EphemeralMessageParameters{ReceiverUserID: userID},
//	})
type EphemeralMessageParameters struct {
	// ReceiverUserID is the user who will receive the message. It is not
	// guaranteed that the user receives the message, especially when they are
	// offline.
	ReceiverUserID int64
	// CallbackQueryID is the identifier of the widget query which triggered
	// the message, if any.
	CallbackQueryID int64
	// ReplaceCallbackQueryMessage shows the ephemeral message in place of the
	// original message. It must be false for callback queries from ephemeral
	// messages, which are edited with the edit-ephemeral-message methods.
	ReplaceCallbackQueryMessage bool
}
