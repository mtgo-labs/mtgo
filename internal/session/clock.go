package session

import "time"

// Clock supplies the current time for MTProto timestamps: outbound message
// IDs, the authorization handshake's unauthenticated frames, server-salt
// validity windows, and validation of inbound message IDs. Now must be safe
// for concurrent use.
//
// The system clock is used when none is configured. Configure one when the
// host clock cannot be trusted — an NTP-calibrated clock, for example — and
// Telegram sees correct timestamps from the first handshake on. Only
// timestamps come from a Clock; timeouts, backoff and keep-alives always run
// on the system clock, so a clock that steps must not disturb them.
type Clock interface {
	Now() time.Time
}

// systemClock is the default Clock.
type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }
