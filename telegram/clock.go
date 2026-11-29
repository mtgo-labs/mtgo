package telegram

import (
	"time"

	"github.com/mtgo-labs/mtgo/internal/session"
	"github.com/mtgo-labs/mtgo/internal/storage"
)

// Clock is the time source MTGO uses for MTProto timestamps: message IDs,
// the authorization handshake, server-salt validity windows, and validation
// of inbound messages. It is the same contract as the clock a Session takes.
//
// The system clock is used unless Config.Clock is set. Set one when the host
// clock cannot be trusted — telegram/ntp provides an NTP-calibrated clock —
// and Telegram sees correct timestamps from the first handshake on, without
// waiting for a bad_msg_notification to reveal the skew.
type Clock = session.Clock

// now is the client's protocol time: the configured clock, or the system
// clock. Timeouts and backoff deliberately keep using time.Now().
func (c *Client) now() time.Time {
	if clk := c.config().Clock; clk != nil {
		return clk.Now()
	}
	return time.Now()
}

// newSession builds a protocol session on the client's device identity and
// clock. The caller must still start it with Connect.
func (c *Client) newSession(dc session.DataCenter, st storage.Storage) (*session.Session, error) {
	dev := c.config().Device
	sess, err := session.NewSession(dc, st, dev.DeviceModel, dev.AppVersion, dev.SystemLangCode, dev.LangCode)
	if err != nil {
		return nil, err
	}
	sess.SetClock(c.config().Clock)
	return sess, nil
}
