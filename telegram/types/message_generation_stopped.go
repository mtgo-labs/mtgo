package types

// MessageGenerationStopped describes an update about a user stopping the
// generation of a message the bot was composing for them.
type MessageGenerationStopped struct {
	// Chat is the chat in which the message was being generated.
	Chat *Chat
	// MessageThreadID is the identifier of the message thread the message was
	// being generated in; 0 when the generation was not in a thread.
	MessageThreadID int32
	// DraftID is the identifier of the message draft whose generation stopped.
	DraftID int64
}
