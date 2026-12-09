package params

// GetChatHistory configures optional parameters for retrieving the history of
// a chat. Fields left at zero values are omitted.
type GetChatHistory struct {
	// Offset is the sequential number of the first message to return. Negative
	// values are also accepted and become useful once OffsetID or OffsetDate
	// is set.
	Offset int
	// OffsetDate is the Unix timestamp of the message to start from: only
	// messages older than it are returned. Zero starts from the newest message.
	OffsetDate int32
	// MinID, when positive, restricts the result to messages with an ID greater
	// than or equal to it.
	MinID int32
	// MaxID, when positive, restricts the result to messages with an ID less
	// than or equal to it.
	MaxID int32
	// Reverse returns the oldest messages first.
	Reverse bool
}
