// Package ntp provides an NTP-calibrated clock for hosts whose system clock
// cannot be trusted.
//
// MTProto timestamps are checked against Telegram's clock within a few
// minutes. A host clock outside that window has its sends rejected with
// bad_msg_notification (msg_id too low or too high), and its own replay
// window silently drops every inbound frame. This package measures the system
// clock's offset against NTP servers and reports corrected time:
//
//	clock, err := ntp.New(ctx, ntp.Options{})
//	if err != nil {
//		return err
//	}
//	go clock.Run(ctx) // keep the offset fresh
//	client, _ := telegram.NewClient(apiID, apiHash, &telegram.Config{Clock: clock})
//
// It speaks SNTP (RFC 4330) over UDP with the standard library only, and
// lives apart from the telegram package so the core client carries no
// dependency on it.
package ntp

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"sync/atomic"
	"time"
)

const (
	defaultPort     = "123"
	defaultTimeout  = 5 * time.Second
	defaultInterval = time.Hour
	packetSize      = 48

	// clientMode is LI = 0, version 4, mode 3 (client).
	clientMode = 0x23
	// serverMode is mode 4 (server); the low three bits of the first byte.
	serverMode = 4

	// ntpEpoch is the seconds between the NTP epoch (1900-01-01) and the
	// Unix epoch. NTP timestamps are unsigned 32-bit seconds since 1900.
	ntpEpoch = 2208988800
)

// DefaultServers are queried when Options.Servers is empty: three
// independently operated pools, tried in order.
var DefaultServers = []string{"time.cloudflare.com", "pool.ntp.org", "time.google.com"}

// Options configures a Clock.
type Options struct {
	// Servers are queried in order until one returns a usable sample. Each is
	// a hostname, reached on UDP port 123, or an explicit host:port. Reachable
	// servers on a restricted network must be listed here. Default:
	// DefaultServers.
	Servers []string
	// Timeout bounds a single server query. Default: 5s.
	Timeout time.Duration
	// Interval is how often Run re-measures the offset. Default: 1h.
	Interval time.Duration
}

// Clock reports the system clock corrected by the offset measured against
// NTP. It is safe for concurrent use and satisfies telegram.Clock.
type Clock struct {
	servers  []string
	timeout  time.Duration
	interval time.Duration

	// offset is what to add to the system clock, in nanoseconds.
	offset atomic.Int64
	// delay is the round-trip delay of the last adopted sample.
	delay atomic.Int64
}

// New measures the offset once and returns a Clock carrying it. It fails only
// when no server returns a usable sample.
func New(ctx context.Context, opts Options) (*Clock, error) {
	c := &Clock{
		servers:  opts.Servers,
		timeout:  opts.Timeout,
		interval: opts.Interval,
	}
	if len(c.servers) == 0 {
		c.servers = DefaultServers
	}
	if c.timeout <= 0 {
		c.timeout = defaultTimeout
	}
	if c.interval <= 0 {
		c.interval = defaultInterval
	}
	if err := c.Sync(ctx); err != nil {
		return nil, err
	}
	return c, nil
}

// Now returns the current time on the NTP-corrected clock.
func (c *Clock) Now() time.Time {
	return time.Now().Add(time.Duration(c.offset.Load()))
}

// Offset returns the correction applied to the system clock: positive when
// the system clock is behind.
func (c *Clock) Offset() time.Duration {
	return time.Duration(c.offset.Load())
}

// Delay returns the round-trip delay of the last adopted sample. A small
// delay means a precise measurement; it is exposed so callers can judge the
// offset's quality.
func (c *Clock) Delay() time.Duration {
	return time.Duration(c.delay.Load())
}

// Sync queries the servers in order and adopts the first usable sample. On
// failure the previous offset is kept.
func (c *Clock) Sync(ctx context.Context) error {
	if len(c.servers) == 0 {
		return errors.New("ntp: no servers configured")
	}
	var errs []error
	for _, server := range c.servers {
		offset, delay, err := query(ctx, server, c.timeout)
		if err != nil {
			if ctx.Err() != nil {
				errs = append(errs, fmt.Errorf("ntp: %s: %w", server, ctx.Err()))
				break
			}
			errs = append(errs, fmt.Errorf("ntp: %s: %w", server, err))
			continue
		}
		c.offset.Store(int64(offset))
		c.delay.Store(int64(delay))
		return nil
	}
	return errors.Join(errs...)
}

// Run re-measures the offset on Options.Interval until ctx ends. A failed
// measurement keeps the previous offset.
func (c *Clock) Run(ctx context.Context) {
	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = c.Sync(ctx)
		}
	}
}

func serverAddr(server string) string {
	if _, _, err := net.SplitHostPort(server); err == nil {
		return server
	}
	return net.JoinHostPort(server, defaultPort)
}

// query performs one SNTP exchange with server and returns the measured
// offset and round-trip delay.
func query(ctx context.Context, server string, timeout time.Duration) (offset, delay time.Duration, err error) {
	queryCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var d net.Dialer
	conn, err := d.DialContext(queryCtx, "udp", serverAddr(server))
	if err != nil {
		return 0, 0, err
	}
	defer conn.Close()
	deadline, ok := queryCtx.Deadline()
	if !ok {
		deadline = time.Now().Add(timeout)
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return 0, 0, err
	}

	t1 := time.Now()
	req := header{liVnMode: clientMode, transmit: encodeTimestamp(t1)}
	if _, err := conn.Write(req.bytes()); err != nil {
		return 0, 0, err
	}
	buf := make([]byte, 512)
	n, err := conn.Read(buf)
	t4 := time.Now()
	if err != nil {
		return 0, 0, err
	}

	resp, err := parseResponse(buf[:n], req.transmit)
	if err != nil {
		return 0, 0, err
	}
	// RFC 4330 §8: offset θ = ((T2 − T1) + (T3 − T4)) / 2 and delay
	// δ = (T4 − T1) − (T3 − T2), with T1 the request's send time, T2 the
	// server's receive time, T3 its transmit time and T4 the reply's arrival.
	t2 := decodeTimestamp(resp.receive)
	t3 := decodeTimestamp(resp.transmit)
	offset = (t2.Sub(t1) + t3.Sub(t4)) / 2
	delay = t4.Sub(t1) - t3.Sub(t2)
	if delay < 0 {
		return 0, 0, fmt.Errorf("negative round-trip delay %s", delay)
	}
	return offset, delay, nil
}

// header is the fixed 48-byte SNTP packet of RFC 4330 §4.
type header struct {
	liVnMode       byte
	stratum        byte
	poll           byte
	precision      byte
	rootDelay      uint32
	rootDispersion uint32
	referenceID    uint32
	reference      uint64
	originate      uint64
	receive        uint64
	transmit       uint64
}

func (h *header) bytes() []byte {
	b := make([]byte, packetSize)
	b[0], b[1], b[2], b[3] = h.liVnMode, h.stratum, h.poll, h.precision
	binary.BigEndian.PutUint32(b[4:8], h.rootDelay)
	binary.BigEndian.PutUint32(b[8:12], h.rootDispersion)
	binary.BigEndian.PutUint32(b[12:16], h.referenceID)
	binary.BigEndian.PutUint64(b[16:24], h.reference)
	binary.BigEndian.PutUint64(b[24:32], h.originate)
	binary.BigEndian.PutUint64(b[32:40], h.receive)
	binary.BigEndian.PutUint64(b[40:48], h.transmit)
	return b
}

// parseResponse validates a reply against the request it answers. A reply is
// usable only when it comes from a synchronized server and echoes this
// request's transmit timestamp as its originate.
func parseResponse(b []byte, sent uint64) (header, error) {
	if len(b) < packetSize {
		return header{}, fmt.Errorf("short reply: %d bytes", len(b))
	}
	h := header{
		liVnMode:       b[0],
		stratum:        b[1],
		poll:           b[2],
		precision:      b[3],
		rootDelay:      binary.BigEndian.Uint32(b[4:8]),
		rootDispersion: binary.BigEndian.Uint32(b[8:12]),
		referenceID:    binary.BigEndian.Uint32(b[12:16]),
		reference:      binary.BigEndian.Uint64(b[16:24]),
		originate:      binary.BigEndian.Uint64(b[24:32]),
		receive:        binary.BigEndian.Uint64(b[32:40]),
		transmit:       binary.BigEndian.Uint64(b[40:48]),
	}
	if mode := h.liVnMode & 0x07; mode != serverMode {
		return header{}, fmt.Errorf("not a server reply: mode %d", mode)
	}
	if h.stratum == 0 {
		return header{}, fmt.Errorf("kiss of death: 0x%08x", h.referenceID)
	}
	if h.stratum > 15 {
		return header{}, fmt.Errorf("invalid stratum %d", h.stratum)
	}
	if h.originate != sent {
		return header{}, fmt.Errorf("reply to another request: originate %#x, sent %#x", h.originate, sent)
	}
	if h.transmit == 0 || h.receive == 0 {
		return header{}, errors.New("unsynchronized server: zero timestamp")
	}
	return h, nil
}

func encodeTimestamp(t time.Time) uint64 {
	seconds := uint64(t.Unix()+ntpEpoch) << 32
	fraction := uint64(int64(t.Nanosecond()) << 32 / 1e9)
	return seconds | fraction
}

func decodeTimestamp(v uint64) time.Time {
	seconds := int64(v>>32) - ntpEpoch
	nanoseconds := int64(v&0xffffffff) * 1e9 >> 32
	return time.Unix(seconds, nanoseconds)
}
