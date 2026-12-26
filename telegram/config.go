package telegram

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mtgo-labs/mtgo/internal/storage"
	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// Proxy holds connection details for routing Telegram traffic through an
// intermediate server. Set this when the client must operate behind a firewall
// or when direct access to Telegram servers is unavailable.
type Proxy struct {
	// Addr is the proxy address in "host:port" format. Required when using a proxy.
	Addr string
	// Username is the optional authentication username for the proxy server.
	Username string
	// Password is the optional authentication password for the proxy server.
	Password string
	// Protocol is the proxy protocol: "socks5", "socks4", "http", "https".
	// When empty, defaults to "socks5".
	Protocol string
}

// MTProxyConfig holds connection details for routing Telegram traffic through
// an MTProxy server. The secret string must be a hex-encoded MTProxy secret:
//
//   - dd-prefixed (17 bytes): "dd05fb7..."+14 hex chars — obfuscated2 with PaddedIntermediate
//   - ee-prefixed (18+ bytes): "ee8523..."+domain hex — fake TLS + obfuscated2
//   - simple (16 bytes): raw 16-byte secret — obfuscated2 with Intermediate
//
// See https://core.telegram.org/mtproto/mtproxy for the protocol specification.
type MTProxyConfig struct {
	// Addr is the MTProxy server address in "host:port" format.
	Addr string
	// Secret is the hex-encoded MTProxy secret string.
	Secret string
}

// HTTPTransportConfig enables MTProto's request/response HTTP transport.
// It is intended for networks that block raw TCP and WebSocket connections.
// MTProto payloads remain end-to-end encrypted; TLS can additionally protect
// transport metadata.
type HTTPTransportConfig struct {
	// URLs optionally overrides the Telegram DC endpoints. Each value must be a
	// complete http:// or https:// URL. When empty, DC /api URLs are generated.
	URLs []string
	// TLS uses HTTPS for generated DC URLs. It has no effect when URLs is set.
	TLS bool
	// MaxInFlight bounds concurrent HTTP requests per session. Defaults to 16.
	MaxInFlight int
	// MaxDelay, WaitAfter, and MaxWait configure encrypted http_wait polling.
	// MaxWait defaults to 25 seconds; the other values default to zero.
	MaxDelay  time.Duration
	WaitAfter time.Duration
	MaxWait   time.Duration
}

// LogConfig controls logging behaviour for the MTProto client. Use it to
// capture protocol-level events for debugging connection or authentication
// issues that are otherwise invisible.
type LogConfig struct {
	// Level sets the minimum severity that will be emitted. Use LogLevelDebug
	// during development and LogLevelError or LogLevelNone in production.
	Level LogLevel
	// File is the path where log output is written. When empty, logs are
	// discarded unless a custom Logger is provided.
	File string
	// MaxSize is the maximum size in bytes a log file may reach before being
	// rotated. A value of 0 disables rotation.
	MaxSize int64
	// Logger allows injecting a custom logging implementation. When set, it
	// takes precedence over File and Level.
	Logger *Logger
}

// DeviceConfig holds device identity reported to Telegram during init.
type DeviceConfig struct {
	// DeviceModel is the hardware model (e.g. "iPhone 15", "Samsung Galaxy S24").
	DeviceModel string
	// SystemVersion is the OS version (e.g. "iOS 17", "Android 14").
	SystemVersion string
	// AppVersion is the client app version (e.g. "1.0.0").
	AppVersion string
	// LangCode is the two-letter ISO 639-1 UI language code (e.g. "en").
	LangCode string
	// SystemLangCode is the device-level language code (e.g. "en-US").
	SystemLangCode string
	// LangPack names the translation pack (e.g. "tdesktop").
	LangPack string
	// TZOffset is the timezone offset in seconds from UTC.
	TZOffset int
	// ClientPlatform identifies the simulated platform.
	ClientPlatform types.ClientPlatform
	// PackageID is the Android package, Apple bundle, or desktop application
	// identifier used by platform-integrated authorization challenges.
	PackageID string
}

// TransportMode selects the MTProto TCP framing mode for direct TCP connections.
type TransportMode int

const (
	// TransportModeAbridged selects the compact MTProto abridged TCP transport.
	TransportModeAbridged TransportMode = iota
	// TransportModeIntermediate selects the fixed 4-byte length-prefix TCP transport.
	TransportModeIntermediate
	// TransportModePaddedIntermediate selects intermediate framing with 0-15 bytes of transport padding.
	TransportModePaddedIntermediate
	// TransportModeFull selects full TCP framing with sequence numbers and CRC32.
	TransportModeFull

	defaultDispatchQueueSize = 256
)

// Config contains every tunable parameter for a Telegram MTProto client.
// Fields that are left at their zero value fall back to the sensible defaults
// defined in DefaultConfig.
//
// Note: this is the client-side options struct, unrelated to tg.Config which is
// the server-returned configuration obtained via help.getConfig.
//
// Example:
//
//	cfg := telegram.Config{
//	    SessionName:    "my_bot",
//	    BotToken:       "123456:ABC-DEF",
//	    InMemory:       true,
//	    DeviceModel:    "MyApp",
//	    SystemVersion:  "1.0",
//	}
//	client, err := telegram.NewClient(apiID, apiHash, &cfg)
type Config struct {
	// APIID is the application identifier obtained from my.telegram.org.
	// Every client must supply a valid ID to authenticate with Telegram.
	APIID int32
	// APIHash is the secret corresponding to APIID, also from my.telegram.org.
	APIHash string
	// DC specifies the datacenter number to connect to initially. When zero,
	// the client resolves the nearest DC automatically during authorization.
	// When Storage already holds an auth key bound to a different DC, the
	// client fails closed unless OverrideDC is true.
	DC int
	// OverrideDC makes the DC configured in Client Config authoritative over
	// any DC ID persisted in Storage or embedded in SessionString.
	//
	// When OverrideDC is true and DC > 0, DC takes strict precedence across
	// DC resolution, session initialization, reconnects, DC option refresh,
	// session lookup, and session export: Storage's DC ID is completely
	// bypassed and ignored rather than merged, fallen back to, or rejected
	// on mismatch or read error.
	//
	// When OverrideDC is false (the default), a non-zero DC still fails closed
	// if Storage already holds an auth key bound to a different DC ID. When
	// OverrideDC is true and DC is zero, no DC override is active and the
	// client falls back to Storage's DC ID and then the default DC (2).
	OverrideDC bool
	// SessionName is a unique label identifying this session. It is stored
	// via Storage.SetSessionID and used by backends to scope queries.
	// When InMemory is true and Storage is nil, the name is only kept
	// in memory.
	SessionName string
	// BotToken is the Telegram Bot API token. Set this instead of
	// PhoneNumber when authenticating as a bot.
	BotToken string
	// SessionString is a string-encoded session (Telethon, Pyrogram, GramJS,
	// mtcute, MTKruto, gogram, gotgproto, or native MTGO1; auto-detected
	// internally by decodeSessionString at the bottom of this file). The client
	// decodes it during initialization; errors are returned from Connect/Start.
	//
	// The native MTGO1 format (MTGO1.<payload>) is self-contained: it also
	// carries the API hash and phone number, so APIID/APIHash need not be
	// passed alongside it.
	//
	// Set this field directly with the session string.
	SessionString string
	// PhoneNumber is the phone number of the Telegram account to authorize,
	// in international format (e.g. "+1234567890").
	PhoneNumber string
	// PhoneCode is the one-time verification code received from Telegram
	// during interactive sign-in. Set programmatically only in automated
	// flows that intercept the code out-of-band.
	PhoneCode string
	// Password is the two-factor authentication password required when the
	// account has 2FA enabled.
	Password string
	// CodeFunc returns the verification code for phone login. When PhoneNumber
	// is set and the session is not yet authorized, Connect calls this function
	// to obtain the OTP. If nil, TerminalCodeFunc (stdin prompt) is used.
	//
	// Example — custom provider:
	//
	//	cfg.CodeFunc = func(ctx context.Context, phone string) (string, error) {
	//	    return readCodeFromWebhook(ctx)
	//	}
	CodeFunc CodeFunc
	// PasswordFunc returns the 2FA password during phone login. Called when
	// the account has two-factor authentication enabled. If nil,
	// TerminalPasswordFunc (stdin prompt) is used.
	PasswordFunc PasswordFunc
	// PasswordSecretFunc returns the 2FA password during phone login in
	// locked memory (LockedBuffer), so it never has to become a Go string.
	// When set it takes precedence over PasswordFunc; TerminalPasswordSecretFunc
	// reads it from stdin.
	PasswordSecretFunc PasswordSecretFunc
	// RecaptchaSolver automatically handles RECAPTCHA_CHECK challenges raised
	// by auth.sendCode. If nil, the original Telegram RPC error is returned.
	RecaptchaSolver RecaptchaSolver
	// WorkDir is the filesystem directory where session files are stored.
	// Defaults to the current working directory when empty.
	WorkDir string
	// InMemory keeps all session data in memory instead of writing it to
	// disk. Useful for short-lived clients or environments with no writable
	// filesystem.
	InMemory bool
	// Proxy routes all MTProto traffic through the specified proxy. Leave nil
	// for a direct connection.
	Proxy *Proxy
	// MTProxy configures an MTProxy connection. When set, the client connects
	// to the given proxy address using the provided dd/ee secret and
	// establishes an obfuscated (and optionally fake-TLS) tunnel to the
	// Telegram data center.
	//
	// Example:
	//
	//	cfg.MTProxy = &telegram.MTProxyConfig{
	//	    Addr:   "proxy.example.com:443",
	//	    Secret: "dd05fb7acb549be047a7c585116581418",
	//	}
	MTProxy *MTProxyConfig
	// HTTPTransport routes MTProto through Telegram's HTTP /api endpoint.
	// It is mutually exclusive with WebSocket and MTProxy.
	HTTPTransport *HTTPTransportConfig
	// TestMode connects to Telegram's test datacenters instead of production.
	// Only useful during library development or integration testing.
	TestMode bool
	// IPv6 forces the client to resolve server addresses to IPv6. Enable when
	// the network only provides IPv6 connectivity.
	IPv6 bool
	// NoUpdates disables the long-poll loop that receives real-time updates.
	// Set to true when the client only needs to send requests, not listen for
	// incoming events.
	NoUpdates bool
	// AutoConnect enables automatic connection on the first operation that
	// requires an active connection, without requiring an explicit Connect call.
	// Reconnection after a dropped connection is controlled separately by
	// ReconnectEnabled. Defaults to false.
	AutoConnect bool
	// SkipUpdates discards all updates that arrived while the client was
	// offline. Prevents a flood of stale messages on reconnection.
	SkipUpdates bool
	// SleepThreshold is the duration the client waits in flood-wait
	// situations before resuming requests. Telegram signals this when rate
	// limits are approached.
	SleepThreshold time.Duration
	// HandlerTimeout is the maximum time an update handler may run before the
	// client cancels its context. Prevents a slow handler from blocking the
	// update pipeline.
	HandlerTimeout time.Duration
	// Timeout is the TCP connection timeout used when dialing Telegram servers.
	// Defaults to 60 seconds.
	Timeout time.Duration
	// ReqTimeout is the default timeout applied to RPC requests when no deadline
	// is set on the context. Defaults to 60 seconds. Enforced minimum of 1 second.
	ReqTimeout time.Duration
	// RetryInterval is a legacy knob that no code path reads (the session
	// transport retry uses its own 100ms→2s exponential backoff). Retained
	// for configuration compatibility; do not set it in new code.
	RetryInterval time.Duration
	// Retries is the number of transport-level attempts per RPC call inside
	// the session (timeouts, connection resets). Non-retryable server errors
	// fail immediately regardless of this setting. The backoff between
	// attempts is exponential (100ms doubling, capped at 2s) and honors the
	// context. Flood waits and reconnect retries are governed separately by
	// SleepThreshold and MaxRPCReconnectRetries. Defaults to 3.
	Retries int
	// MaxConcurrentTrans limits how many file transfers may run in parallel.
	// Keep low on bandwidth-constrained networks to avoid throttling.
	MaxConcurrentTrans int
	// DispatchWorkers sets the number of session workers used to TL-decode
	// incoming messages before result/update dispatch. Values <= 0 use
	// runtime.GOMAXPROCS(0). Increase for I/O-heavy update handling; keep near
	// CPU count for CPU-heavy decoding.
	DispatchWorkers int
	// DispatchQueueSize sets the bounded queue capacity for incoming messages
	// waiting for TL decode. Values <= 0 use the default 256. Larger values
	// absorb bursts at the cost of memory; smaller values apply backpressure
	// sooner under high traffic.
	DispatchQueueSize int
	// MaxMessageCacheSize caps the number of messages retained in the
	// internal cache. Older entries are evicted when the limit is exceeded.
	MaxMessageCacheSize int
	// MaxTopicCacheSize caps the number of forum topics retained in the
	// internal cache. Older entries are evicted when the limit is exceeded.
	// Defaults to 1000.
	MaxTopicCacheSize int
	// PeerCacheSize caps the number of peer and username entries cached in memory.
	// When the limit is exceeded, the oldest entries are evicted (FIFO).
	// 0 disables the limit; the default is 5000.
	PeerCacheSize int
	// PeerIndexTTL bounds how long cached username→ID and phone→ID mappings
	// stay fresh; older mappings are dropped on next use and re-resolved, so
	// renamed peers recover without a restart. 0 applies the 24h default
	// (matching mtcute/MTKruto); a negative value disables expiry.
	PeerIndexTTL time.Duration
	// ParseMode selects the default formatting mode for message text.
	// Use params.ParseModeMarkdown, params.ParseModeHTML, or a raw string
	// like "MarkdownV2". Zero value means no parsing.
	ParseMode params.ParseMode
	// HidePassword masks the 2FA password in logs and error messages. Enable
	// in production to prevent accidental credential leakage.
	HidePassword bool
	// LinkPreviewOptions sets global defaults for link previews on outgoing
	// text messages. Per-call options override them: a call that sets its own
	// preview URL shows it even when IsDisabled is set here. Text edits take
	// every default except URL. PreferSmallMedia and PreferLargeMedia need a
	// URL, from here or from the call.
	// Inline query results do not use these defaults. Ephemeral messages do
	// not take IsDisabled: the request that sends them has no flag for it.
	LinkPreviewOptions *types.LinkPreviewOptions
	// Takeout enables a takeout session for exporting Telegram data. After the
	// client connects and the account is authorized, the session is
	// initialized with account.initTakeoutSession and every API call, file
	// downloads included, is wrapped in invokeWithTakeout; history exports are
	// far less prone to FloodWait this way. Only available for user accounts;
	// bots ignore this setting. Implies NoUpdates=true.
	//
	// The session is never finished implicitly: call FinishTakeoutSession when
	// the export ends. When Telegram defers the session
	// (TAKEOUT_INIT_DELAY), waits up to SleepThreshold are slept through and
	// longer ones fail the API call with a *TakeoutInitDelayError. Use
	// StartTakeoutSession instead to control the session's lifetime yourself.
	Takeout bool
	// TakeoutOptions selects the data a takeout session may export. The zero
	// value exports everything (DefaultTakeoutOptions).
	TakeoutOptions TakeoutOptions
	// FetchReplies resolves reply-to references so that quoted messages are
	// included in the incoming Message object.
	FetchReplies bool
	// FetchTopics loads forum topic metadata alongside messages from
	// supergroups that have topics enabled.
	FetchTopics bool
	// FetchStories retrieves user stories in addition to regular updates.
	// Only relevant when the client needs to present story content.
	FetchStories bool
	// FetchStickers downloads sticker metadata so that sticker messages
	// include the full Sticker object rather than just a document reference.
	FetchStickers bool
	// ClientPlatform identifies the simulated device platform sent to
	// Telegram during initialization. Affects which features Telegram exposes.
	ClientPlatform types.ClientPlatform
	// Device configures the device identity reported to Telegram.
	// When set, its fields override the top-level AppVersion, DeviceModel,
	// SystemVersion, LangCode, LangPack, SystemLangCode, TZOffset, and
	// ClientPlatform fields for backwards compatibility.
	//
	// Migration: the deprecated top-level fields (AppVersion, DeviceModel,
	// SystemVersion, LangCode, LangPack, SystemLangCode, TZOffset) are
	// preserved for backwards compatibility and will be removed in v2.
	// New code should use Device directly instead.
	Device DeviceConfig
	// AppVersion is the version string reported to Telegram. Used by
	// Telegram's infrastructure for client identification.
	//
	// Deprecated: use Device.AppVersion instead. Will be removed in v2.
	AppVersion string
	// DeviceModel is the hardware model reported to Telegram (e.g.
	// "Samsung Galaxy S24"). Affects session display in active sessions.
	//
	// Deprecated: use Device.DeviceModel instead. Will be removed in v2.
	DeviceModel string
	// SystemVersion is the operating system version reported to Telegram
	// (e.g. "Android 14").
	//
	// Deprecated: use Device.SystemVersion instead. Will be removed in v2.
	SystemVersion string
	// LangCode is the two-letter ISO 639-1 language code for the client's
	// UI language (e.g. "en", "ru").
	//
	// Deprecated: use Device.LangCode instead. Will be removed in v2.
	LangCode string
	// LangPack names the translation pack to use (e.g. "tdesktop" for the
	// desktop client pack). Affects server-side localisation of prompts.
	//
	// Deprecated: use Device.LangPack instead. Will be removed in v2.
	LangPack string
	// SystemLangCode is the device-level language code reported to Telegram.
	// Used for localisation of security notifications.
	//
	// Deprecated: use Device.SystemLangCode instead. Will be removed in v2.
	SystemLangCode string
	// TZOffset is the timezone offset in seconds from UTC. Telegram uses this
	// to display timestamps in the correct local time.
	//
	// Deprecated: use Device.TZOffset instead. Will be removed in v2.
	TZOffset int
	// TransportMode selects the MTProto TCP framing mode for direct TCP
	// connections. When zero (TransportModeAbridged), NewClient uses the
	// compact abridged transport. Other valid values are
	// TransportModeIntermediate, TransportModePaddedIntermediate, and
	// TransportModeFull.
	TransportMode TransportMode
	// SavePeers persists encountered peer identifiers to the configured
	// storage backend (Config.Storage) so that they survive restarts without
	// re-fetching.
	//
	// It defaults to true, but only when NewClient receives a nil Config.
	// Whenever a Config is passed the field is taken as given — false is
	// honored rather than replaced by the default — so leave it unset to keep
	// the session file auth-only with the peer cache in memory, and set it
	// explicitly to keep persisting.
	SavePeers bool
	// Storage is an optional storage backend for persisting session data.
	// When set, it takes precedence over InMemory and file-based session
	// storage. Use the helper constructors from sub-packages:
	//
	//   sqlite.New("bot.db")
	//   postgres.New(postgres.Config{...})
	//   mongodb.New(ctx, mongodb.Config{...})
	//   storage.NewMemory()
	//
	// If Storage is nil, SessionName is set, and InMemory is false,
	// the client auto-creates an in-memory storage.
	// Or wrap a custom adapter with storage.NewAdapter(adapter).
	//
	// A session database must have exactly one open writer per process
	// lifetime: two handles interleaving session state (seq/ack, salts)
	// corrupt RPC traffic in ways that surface as plausible server-side
	// errors. The sqlite backend enforces this with an exclusive lock at
	// open and fails with *sqlite.SessionInUseError (naming the holding
	// PID) when the file is already open elsewhere — for example by a
	// leftover previous instance.
	Storage storage.Storage
	// WebSocket routes MTProto traffic over a WebSocket connection instead of
	// plain TCP. Useful behind restrictive firewalls that block raw TCP but
	// allow HTTP upgrades.
	WebSocket bool
	// WebSocketTLS enables TLS encryption on the WebSocket transport. Should
	// be true in production to prevent MITM attacks on the WS connection.
	WebSocketTLS bool
	// WSDialer, when set, replaces the default WebSocket dialer used when
	// WebSocket is true. Use this to inject a custom WebSocket implementation
	// — most notably a browser WebSocket (via syscall/js) for GOOS=js GOARCH=wasm
	// builds.
	//
	// The dialer must return a fully-framed net.Conn (obfuscated2 layer applied).
	// Callers supplying a raw bytestream (e.g. a browser WebSocket stream) should
	// wrap their factory with NewWSDialer, which applies the obfuscation layer
	// internally so the caller never touches internal/transport:
	//
	//	cfg.WebSocket = true
	//	cfg.WebSocketTLS = true
	//	cfg.WSDialer = telegram.NewWSDialer(browserRawWSFactory)
	//
	// Has no effect unless WebSocket is true.
	WSDialer func(ctx context.Context, addr string) (net.Conn, error)
	// ServerAddr is an optional override for the DC address to connect to.
	// When set, the client treats this endpoint as authoritative instead of
	// resolving addresses from the built-in datacenter map, Storage, or
	// server-returned help.getConfig options. Format: "host:port".
	//
	// Example:
	//
	//	cfg.ServerAddr = "149.154.167.50:443"
	ServerAddr string
	// LocalAddr is the local network address to bind when dialing the server.
	// Useful on multi-homed hosts that need to pin outbound connections to a
	// specific interface. Format: "host:port" (use :0 for auto port).
	//
	// Example:
	//
	//	cfg.LocalAddr = "192.168.1.100:0"
	LocalAddr string
	// Log configures MTProto-level logging for the client. Use it to capture
	// protocol events for debugging connection or authentication issues.
	Log LogConfig

	// ReconnectEnabled enables automatic reconnection when the underlying
	// transport is interrupted. When true, the client retries with exponential
	// backoff up to ReconnectMaxAttempts. Defaults to true.
	ReconnectEnabled bool
	// ReconnectBaseDelay is the initial delay before the first reconnection
	// attempt. Subsequent attempts double the delay until ReconnectMaxDelay
	// is reached. Defaults to 1 second.
	ReconnectBaseDelay time.Duration
	// ReconnectMaxDelay caps the exponential backoff delay between reconnection
	// attempts. Defaults to 60 seconds.
	ReconnectMaxDelay time.Duration
	// ReconnectMaxAttempts is the maximum number of reconnection tries before
	// giving up and reporting a permanent failure. A value of 0 means unlimited
	// retries.
	ReconnectMaxAttempts int
	// HealthEnabled activates periodic health-check pings to the server to
	// detect stale connections early. When false, disconnections are only
	// discovered on the next RPC call. Defaults to true.
	HealthEnabled bool
	// HealthPingInterval is the time between successive health-check pings.
	// Shorter intervals detect failures faster but consume more bandwidth.
	// Defaults to 60 seconds.
	HealthPingInterval time.Duration
	// HealthPongTimeout is the minimum time to wait for a pong response before
	// treating the connection as dead. RTT variation may extend this timeout.
	// Defaults to 30 seconds.
	HealthPongTimeout time.Duration
	// UpdateSilenceTimeout bounds how long the client may receive no updates
	// before it re-establishes its update subscription: it re-identifies the
	// current server-side session (initConnection-wrapped RPC), re-fetches
	// updates.getState, and fires the reconnect hooks so gap recovery can
	// run. The update documentation lists "no updates for 15 minutes or
	// longer" as a mandatory gap-recovery trigger; wedged server-side session
	// state is otherwise invisible because pings keep being answered.
	// See https://core.telegram.org/api/updates#recovering-gaps. Defaults to
	// 15 minutes; set to a negative value to disable the watchdog.
	UpdateSilenceTimeout time.Duration

	// PFS enables Perfect Forward Secrecy mode where temporary auth keys
	// are used for message encryption instead of the permanent key. Temp
	// keys are generated per connection via DH exchange and bound to the
	// permanent key. Generation and binding fail closed when PFS is enabled.
	// When false (default), the permanent auth key is used directly.
	// Ported from td/td/telegram/net/Session.cpp:1488-1498 (auth_loop PFS).
	PFS bool
	// ConnPoolTTL is the time-to-live for cached warm connections in the
	// connection pool. Connections cached within this window are reused
	// on reconnect instead of dialing fresh. Defaults to 10 seconds.
	// Ported from td/td/telegram/net/ConnectionCreator.cpp (READY_CONNECTIONS_TIMEOUT).
	ConnPoolTTL time.Duration
	// DCPoolSize bounds the number of persistent connections created for each
	// non-primary DC. Values above 1 enable health-aware request scheduling;
	// values above 16 are clamped. Defaults to 1 to avoid multiplying connection
	// count in large multi-account deployments.
	DCPoolSize int
	// UploadPoolSize controls the number of parallel upload sessions created
	// on the home DC for file uploads. Each session shares the main session's
	// permanent auth key (no DH exchange) and runs its own TCP connection.
	// The effective size never exceeds the file's part count or the upload
	// worker count. Defaults to 8 for throughput (matching Telegram Desktop's
	// media session cap); set to 1 to use the main session only.
	UploadPoolSize int
	// EndpointCoolDown is the time to wait before retrying a failed DC
	// endpoint. Failed endpoints are skipped until the cool-down expires.
	// Defaults to 16 seconds.
	// Ported from td/td/telegram/net/ConnectionCreator.cpp (MAX_BACKOFF desktop).
	EndpointCoolDown time.Duration
	// ---- Production Hardening (003-production-hardening) ----
	// All fields below are opt-in: zero-value = current behavior (Constitution
	// Principle IV). Enable them for high-throughput production deployments.

	// MaxInFlightRPCs enables overload-controlled RPC admission. When > 0, RPCs
	// are admitted through a semaphore: high-priority RPCs wait up to
	// AdmissionDeadline for a slot; low-priority RPCs fast-fail immediately
	// when at capacity (returning ErrOverload). When 0 (default), all RPCs are
	// admitted unconditionally (current behavior).
	MaxInFlightRPCs int
	// AdmissionDeadline bounds the wait for high-priority RPC admission under
	// overload. When 0 and MaxInFlightRPCs > 0, defaults to 5s.
	AdmissionDeadline time.Duration

	// OutboundBatchEnabled enables outbound container packing for low-priority
	// bulk RPCs queued within a short window. High-priority interactive RPCs
	// always bypass the batcher. When false (default), each RPC is sent as a
	// separate encrypted message.
	OutboundBatchEnabled bool
	// OutboundMaxContainerBytes caps the serialized size of a single container.
	// When 0 and OutboundBatchEnabled is true, defaults to 1 MiB.
	OutboundMaxContainerBytes int
	// OutboundCoalesceWindow is the max time low-priority RPCs wait for
	// additional work before sending. When 0 and OutboundBatchEnabled is true,
	// defaults to 10ms.
	// Set to -1 to disable the coalesce window (items already queued are
	// packed, but the batcher does not wait for more).
	OutboundCoalesceWindow time.Duration

	// RSAKeyRotationInterval enables the PublicRsaKeyWatchdog: a background
	// loop that fetches refreshed server RSA keys and verifies each against
	// the bundled trust root before accepting. When > 0, the watchdog runs on
	// this interval. When 0 (default), the bundled static keys are used
	// exclusively (current behavior).
	RSAKeyRotationInterval time.Duration

	// AlwaysObfuscate wraps direct TCP connections in the obfuscated2
	// transport, mirroring tdesktop which always obfuscates even non-proxy
	// connections. This prevents ISP/DPI from identifying the connection as
	// MTProto by the transport tag byte. When false (default), direct
	// connections use the raw transport (Abridged/Intermediate/Full).
	// MTProxy connections are always obfuscated regardless of this flag.
	AlwaysObfuscate bool

	// RetryRPCOnReconnect enables automatic retry of in-flight RPC calls
	// when the transport disconnects. When enabled, Client.Invoke
	// transparently waits for reconnection and re-sends the query on the
	// new session instead of returning ErrSessionClosed to the caller.
	//
	// Callers see only a latency spike, not an error. The retry budget is
	// bounded by MaxRPCReconnectRetries and the caller's context deadline.
	//
	// MTGO only replays methods classified as safe. Delivery-uncertain calls
	// return RPCDeliveryError instead of being replayed; RPCReplaySafe can opt
	// additional application-specific idempotent methods into replay.
	RetryRPCOnReconnect bool

	// MaxRPCReconnectRetries limits how many reconnect-retry cycles a single
	// Invoke call tolerates before surfacing the error. Defaults to 3 when
	// RetryRPCOnReconnect is enabled and this is 0. Set to -1 for unlimited
	// retries (bounded only by the context deadline).
	MaxRPCReconnectRetries int
	// RPCReplaySafe optionally marks additional queries safe to replay after an
	// uncertain disconnect. MTGO already recognizes read-only methods. Return
	// true only when repeating the operation cannot duplicate side effects.
	RPCReplaySafe func(tg.TLObject) bool
	// Telemetry receives structured RPC and connection observations. Nil keeps
	// the hot path free of telemetry work and dependencies.
	Telemetry Telemetry
	// Clock supplies the time used for MTProto timestamps: message IDs, the
	// authorization handshake, server-salt validity, and inbound message
	// validation. Nil uses the system clock.
	//
	// Set it when the host clock may be wrong — telegram/ntp provides an
	// NTP-calibrated clock — so Telegram sees correct timestamps from the
	// first handshake on. Timeouts, backoff and keep-alives always run on the
	// system clock.
	Clock Clock
}

// DeviceTDesktopWindows returns a DeviceConfig that mimics Telegram Desktop
// on Windows, matching the device identity tdesktop reports. Use this to
// blend in with desktop clients in environments where client fingerprinting
// matters.
//
// Example:
//
//	cfg.Device = telegram.DeviceTDesktopWindows()
func DeviceTDesktopWindows() DeviceConfig {
	return DeviceConfig{
		DeviceModel:    "Desktop",
		SystemVersion:  "Windows 10",
		AppVersion:     "5.10.0 x64",
		LangPack:       "tdesktop",
		LangCode:       "en",
		SystemLangCode: "en-US",
		ClientPlatform: types.ClientPlatformDesktop,
		PackageID:      "org.telegram.desktop",
	}
}

// DefaultConfig provides production-ready defaults for a new client. Override
// individual fields as needed—any zero-value field will fall back to the value
// specified here.
//
// Example:
//
//	cfg := telegram.DefaultConfig
//	cfg.SessionName = "my_session"
//	cfg.InMemory = true
//	client, err := telegram.NewClient(apiID, apiHash, &cfg)
var DefaultConfig = Config{
	Retries:             3,
	SleepThreshold:      10 * time.Second,
	Timeout:             60 * time.Second,
	ReqTimeout:          15 * time.Second,
	RetryInterval:       5 * time.Second,
	MaxConcurrentTrans:  1,
	DispatchQueueSize:   defaultDispatchQueueSize,
	MaxMessageCacheSize: 1000,
	MaxTopicCacheSize:   1000,
	PeerCacheSize:       5000,
	Device: DeviceConfig{
		DeviceModel:    "MTGo",
		SystemVersion:  "1.0.0",
		AppVersion:     "1.0.0",
		LangPack:       "tdesktop",
		LangCode:       "en",
		SystemLangCode: "en",
		ClientPlatform: types.ClientPlatformAndroid,
	},
	SkipUpdates:          true,
	TransportMode:        TransportModeAbridged,
	SavePeers:            true,
	WebSocketTLS:         true,
	FetchReplies:         true,
	FetchTopics:          true,
	FetchStories:         true,
	FetchStickers:        true,
	ReconnectEnabled:     true,
	ReconnectBaseDelay:   1 * time.Second,
	ReconnectMaxDelay:    60 * time.Second,
	HealthEnabled:        true,
	HealthPingInterval:   60 * time.Second,
	HealthPongTimeout:    30 * time.Second,
	UpdateSilenceTimeout: 15 * time.Minute,
	ConnPoolTTL:          10 * time.Second,
	DCPoolSize:           1,
	UploadPoolSize:       8,
	EndpointCoolDown:     16 * time.Second,
}

// ---------------------------------------------------------------------------
// Session strings
//
// A session string is the portable form of an authorized session: the DC,
// server address and port, the 256-byte auth key and, where the format
// carries them, the account identity and API credentials. Config.SessionString
// accepts one and Client.ExportSessionString produces one.
//
// Every supported format decodes into sessionStringData and encodes from it,
// so conversion is always format -> sessionStringData -> format, never
// format to format directly. Only the auth key is guaranteed to survive a
// cross-format round trip; the other fields depend on what the source format
// stores.
//
// Encoders and decoders target the canonical upstream wire format. When
// changing one, cross-check the upstream library's source rather than
// guessing. Format detection (detectSessionFormat) is a fixed-precedence
// chain of structural heuristics: an ambiguous string can be misrouted to an
// earlier heuristic, so re-run the round-trip and detection tests in
// config_session_string_test.go after touching an encoding.
// ---------------------------------------------------------------------------

// sessionFormat identifies a session string encoding format.
type sessionFormat string

const (
	formatTelethon  sessionFormat = "telethon"
	formatPyrogram  sessionFormat = "pyrogram"
	formatGramJS    sessionFormat = "gramjs"
	formatMtcute    sessionFormat = "mtcute"
	formatMTKruto   sessionFormat = "mtkruto"
	formatGogram    sessionFormat = "gogram"
	formatGotgproto sessionFormat = "gotgproto"
	formatMTGO      sessionFormat = "mtgo"
)

// allSessionFormats lists every supported format.
var allSessionFormats = []sessionFormat{
	formatTelethon,
	formatPyrogram,
	formatGramJS,
	formatMtcute,
	formatMTKruto,
	formatGogram,
	formatGotgproto,
	formatMTGO,
}

// sessionStringData holds the common fields extracted from any session format. Not
// every field is populated by every format — the auth key and DC ID are
// always present; the rest depend on the source.
type sessionStringData struct {
	DCID          int    // data center ID (1-5)
	ServerAddress string // IP address or hostname
	Port          int    // server port
	AuthKey       []byte // 256-byte MTProto authorization key
	AppID         int32  // API ID from my.telegram.org
	TestMode      bool   // connected to test servers
	UserID        int64  // authenticated user/bot ID
	IsBot         bool   // whether the account is a bot
	// APIHash is the 32-hex-char API hash from my.telegram.org. Only the
	// native mtgo format carries it.
	APIHash string
	// PhoneNumber is the account phone in international format. Only the
	// native mtgo format carries it; it is empty for bot sessions.
	PhoneNumber string
}

// decodeSessionString auto-detects the session string format and decodes it.
func decodeSessionString(str string) (*sessionStringData, sessionFormat, error) {
	if str == "" {
		return nil, "", fmt.Errorf("empty session string")
	}

	// Try detected format first.
	if f := detectSessionFormat(str); f != "" {
		if s, err := decodeSessionStringByFormat(str, f); err == nil {
			return s, f, nil
		}
	}

	// Brute-force: try all formats.
	for _, f := range allSessionFormats {
		if s, err := decodeSessionStringByFormat(str, f); err == nil {
			return s, f, nil
		}
	}

	return nil, "", fmt.Errorf("unable to detect session format")
}

// encodeSessionString encodes a session into the specified format.
func encodeSessionString(s *sessionStringData, format sessionFormat) (string, error) {
	switch format {
	case formatTelethon:
		return encodeTelethonSession(s)
	case formatPyrogram:
		return encodePyrogramSession(s)
	case formatGramJS:
		return encodeGramJSSession(s)
	case formatMtcute:
		return encodeMtcuteSession(s)
	case formatMTKruto:
		return encodeMTKrutoSession(s)
	case formatGogram:
		return encodeGogramSession(s)
	case formatGotgproto:
		return encodeGotgprotoSession(s)
	case formatMTGO:
		return encodeMTGOSession(s)
	default:
		return "", fmt.Errorf("unsupported format: %s", format)
	}
}

// convertSessionString decodes a session from any format and re-encodes it to the target.
func convertSessionString(str string, to sessionFormat) (string, error) {
	s, _, err := decodeSessionString(str)
	if err != nil {
		return "", err
	}
	return encodeSessionString(s, to)
}

// detectSessionFormat attempts to identify the format without fully decoding.
func detectSessionFormat(str string) sessionFormat {
	if str == "" {
		return ""
	}

	// mtgo: "MTGO<version>." prefix. Check first — the header is unambiguous.
	if _, _, ok := splitMTGOPrefix(str); ok {
		return formatMTGO
	}

	// gogram: prefix "1BvE" or "1BvX".
	if len(str) > 4 && (str[:4] == gogramPrefix || str[:4] == gogramPrefixLegacy) {
		return formatGogram
	}

	// gotgproto: base64std JSON. Check early — JSON is unambiguous.
	if raw, err := tryB64Std(str); err == nil {
		if looksLikeJSON(raw) {
			return formatGotgproto
		}
	}

	// Telethon or GramJS: start with "1".
	if len(str) > 1 && str[0] == '1' {
		// Telethon uses URL-safe base64 (contains - or _).
		// GramJS uses standard base64 (contains + or /).
		rest := str[1:]
		if isStdBase64(rest) {
			return formatGramJS
		}
		return formatTelethon
	}

	// Pyrogram: base64url, decodes to exactly 271 bytes.
	if payload, err := tryB64URL(str); err == nil {
		if len(payload) == 271 {
			return formatPyrogram
		}
	}

	// mtcute: first decoded byte is 3 (version).
	if payload, err := tryB64URL(str); err == nil {
		if len(payload) >= 5 && payload[0] == mtcuteVersion {
			return formatMtcute
		}
	}

	// MTKruto: RLE-encoded base64url. Last-resort heuristic.
	if payload, err := tryB64URL(str); err == nil {
		decoded := rleDecode(payload)
		if len(decoded) >= 4 {
			// Check if it starts with a valid TL string length.
			if _, _, err := readTLBytes(decoded, 0); err == nil {
				return formatMTKruto
			}
		}
	}

	return ""
}

func decodeSessionStringByFormat(str string, f sessionFormat) (*sessionStringData, error) {
	switch f {
	case formatTelethon:
		return decodeTelethonSession(str)
	case formatPyrogram:
		return decodePyrogramSession(str)
	case formatGramJS:
		return decodeGramJSSession(str)
	case formatMtcute:
		return decodeMtcuteSession(str)
	case formatMTKruto:
		return decodeMTKrutoSession(str)
	case formatGogram:
		return decodeGogramSession(str)
	case formatGotgproto:
		return decodeGotgprotoSession(str)
	case formatMTGO:
		return decodeMTGOSession(str)
	default:
		return nil, fmt.Errorf("unsupported format: %s", f)
	}
}

// dcAddresses maps Telegram DC IDs to their default server addresses.
// Used as a fallback when the source format does not include a server
// address (e.g., Pyrogram string sessions omit the IP).
var dcAddresses = map[int]string{
	1: "149.154.175.50",
	2: "149.154.167.51",
	3: "149.154.175.100",
	4: "149.154.167.91",
	5: "91.108.56.165",
	// Test DCs
	-1: "149.154.175.50",
	-2: "149.154.167.51",
	-3: "149.154.175.100",
	-4: "149.154.167.91",
	-5: "91.108.56.165",
}

// defaultPort is the standard Telegram MTProto port.
const defaultPort = 443

// dcAddr returns the default server address for a DC ID, or empty if unknown.
func dcAddr(dcID int) string {
	return dcAddresses[dcID]
}

// fillDefaults populates ServerAddress and Port from DC defaults if they are
// zero. This is called after decoding formats that omit these fields, and
// should be called after constructing a sessionStringData by hand.
func (s *sessionStringData) fillDefaults() {
	if s.ServerAddress == "" {
		if addr := dcAddr(s.DCID); addr != "" {
			s.ServerAddress = addr
		}
	}
	if s.Port == 0 {
		s.Port = defaultPort
	}
}

// validate checks that the session has the minimum required fields.
func (s *sessionStringData) validate() error {
	if len(s.AuthKey) != 256 {
		return fmt.Errorf("auth_key must be 256 bytes, got %d", len(s.AuthKey))
	}
	if s.DCID == 0 {
		return fmt.Errorf("dc_id is zero")
	}
	return nil
}

// tryB64URL tries to decode a URL-safe base64 string (with or without padding).
func tryB64URL(s string) ([]byte, error) {
	if b, err := base64.URLEncoding.DecodeString(padBase64(s)); err == nil {
		return b, nil
	}
	return base64.RawURLEncoding.DecodeString(s)
}

// tryB64Std tries to decode a standard base64 string.
func tryB64Std(s string) ([]byte, error) {
	if b, err := base64.StdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.RawStdEncoding.DecodeString(s)
}

// isStdBase64 reports whether the string uses standard base64 charset
// (contains + or /) vs URL-safe (- or _).
func isStdBase64(s string) bool {
	return strings.ContainsAny(s, "+/")
}

// looksLikeJSON reports whether the data starts with '{' or '['.
func looksLikeJSON(data []byte) bool {
	for _, b := range data {
		if b == ' ' || b == '\n' || b == '\r' || b == '\t' {
			continue
		}
		return b == '{' || b == '['
	}
	return false
}

// TL serialization helpers — used by mtcute and MTKruto formats.

// tlBytes encodes data using TL bytes serialization (length-prefixed, 4-byte
// aligned).
func tlBytes(data []byte) []byte {
	length := len(data)
	buf := make([]byte, 0, length+8)

	if length <= 253 {
		buf = append(buf, byte(length))
	} else {
		buf = append(buf, 0xFE)
		buf = append(buf, byte(length), byte(length>>8), byte(length>>16))
	}

	buf = append(buf, data...)

	padLen := (4 - (len(buf) % 4)) % 4
	for range padLen {
		buf = append(buf, 0)
	}

	return buf
}

// readTLBytes reads TL-encoded bytes starting at offset, returning the data
// and the new offset (aligned to 4 bytes).
func readTLBytes(data []byte, off int) ([]byte, int, error) {
	if off >= len(data) {
		return nil, 0, fmt.Errorf("offset %d out of bounds (len %d)", off, len(data))
	}

	startOff := off
	var length int

	if data[off] <= 253 {
		length = int(data[off])
		off++
	} else {
		off++
		if off+3 > len(data) {
			return nil, 0, fmt.Errorf("not enough bytes for TL length prefix")
		}
		length = int(data[off]) | int(data[off+1])<<8 | int(data[off+2])<<16
		off += 3
	}

	if off+length > len(data) {
		return nil, 0, fmt.Errorf("TL bytes extend past payload (need %d, have %d)", length, len(data)-off)
	}

	result := data[off : off+length]
	off += length

	// Advance past padding to next 4-byte boundary from startOff.
	entryEnd := startOff + ((off-startOff)+3)&^3
	if entryEnd > len(data) {
		entryEnd = off
	}

	return result, entryEnd, nil
}

// tlBoolTrue and tlBoolFalse are the TL boolean constants.
const (
	tlBoolTrue  uint32 = 0x997275B5
	tlBoolFalse uint32 = 0xBC799737
)

// tlBool encodes a bool as 4 TL bytes.
func tlBool(v bool) []byte {
	buf := make([]byte, 4)
	if v {
		binary.LittleEndian.PutUint32(buf, tlBoolTrue)
	} else {
		binary.LittleEndian.PutUint32(buf, tlBoolFalse)
	}
	return buf
}

// readTLBool reads a 4-byte TL bool.
func readTLBool(b []byte) bool {
	return binary.LittleEndian.Uint32(b) == tlBoolTrue
}

// isIPv6 reports whether addr contains a colon (heuristic for IPv6).
func isIPv6(addr string) bool {
	for i := 0; i < len(addr); i++ {
		if addr[i] == ':' {
			return true
		}
	}
	return false
}

// RLE encoding used by MTKruto.
//
// Encodes runs of zero bytes as 0x00 <count>. Non-zero bytes pass through
// unchanged. Runs longer than 255 are split into multiple 0x00 <255> pairs.

// rleEncode RLE-encodes data.
func rleEncode(data []byte) []byte {
	result := make([]byte, 0, len(data))
	var n int

	for _, b := range data {
		if b == 0 {
			if n == 255 {
				result = append(result, 0, byte(n))
				n = 1
			} else {
				n++
			}
		} else {
			if n > 0 {
				result = append(result, 0, byte(n))
				n = 0
			}
			result = append(result, b)
		}
	}

	if n > 0 {
		result = append(result, 0, byte(n))
	}

	return result
}

// rleDecode RLE-decodes data.
func rleDecode(data []byte) []byte {
	result := make([]byte, 0, len(data))
	z := false

	for _, b := range data {
		if b == 0 {
			z = true
			continue
		}
		if z {
			for range int(b) {
				result = append(result, 0)
			}
			z = false
		} else {
			result = append(result, b)
		}
	}

	return result
}

// encodeTelethonSession encodes a session in Telethon string format.
//
// Telethon's StringSession has a single version (prefix "1") and stores only
// what's needed to connect — it never serializes api_id:
//
//	"1" + base64url(dc[1] + ip[4|16] + port[2 BE] + authkey[256])
//
// Mirrors Telethon v1 sessions/string.py (struct ">B{}sH256s", CURRENT_VERSION
// = "1"). AppID is dropped from the wire format on purpose.
func encodeTelethonSession(s *sessionStringData) (string, error) {
	if err := s.validate(); err != nil {
		return "", err
	}

	ip := net.ParseIP(s.ServerAddress)
	if ip == nil {
		ip = net.IPv4(0, 0, 0, 0)
	}

	var ipBytes []byte
	if ip4 := ip.To4(); ip4 != nil {
		ipBytes = ip4
	} else {
		ipBytes = ip.To16()
	}

	buf := make([]byte, 0, 1+len(ipBytes)+2+256)
	buf = append(buf, byte(s.DCID))
	buf = append(buf, ipBytes...)

	portBuf := make([]byte, 2)
	binary.BigEndian.PutUint16(portBuf, uint16(s.Port))
	buf = append(buf, portBuf...)

	buf = append(buf, s.AuthKey...)

	return "1" + base64.URLEncoding.EncodeToString(buf), nil
}

// decodeTelethonSession decodes a Telethon session string. Telethon has a single
// version (prefix "1"), storing dc + ip + port + auth_key. No api_id.
func decodeTelethonSession(str string) (*sessionStringData, error) {
	if len(str) < 2 || str[0] != '1' {
		return nil, fmt.Errorf("not a Telethon session string")
	}

	payload, err := base64.URLEncoding.DecodeString(str[1:])
	if err != nil {
		payload, err = base64.RawURLEncoding.DecodeString(str[1:])
		if err != nil {
			return nil, fmt.Errorf("telethon: base64 decode: %w", err)
		}
	}

	if len(payload) < 1+4+2+256 {
		return nil, fmt.Errorf("telethon: payload too short (%d bytes)", len(payload))
	}

	off := 0
	dcID := int(payload[off])
	off++

	// IP: 4 bytes (IPv4) or 16 bytes (IPv6). Determine by payload length.
	var ipLen int
	remaining := len(payload) - off
	for _, candidate := range []int{4, 16} {
		if remaining == candidate+2+256 {
			ipLen = candidate
			break
		}
	}
	if ipLen == 0 {
		ipLen = 4 // default to IPv4
	}

	if off+ipLen > len(payload) {
		return nil, fmt.Errorf("telethon: IP exceeds payload")
	}

	ip := net.IP(payload[off : off+ipLen])
	off += ipLen
	serverAddr := ip.String()

	if off+2 > len(payload) {
		return nil, fmt.Errorf("telethon: port out of range")
	}
	port := int(binary.BigEndian.Uint16(payload[off : off+2]))
	off += 2

	if off+256 > len(payload) {
		return nil, fmt.Errorf("telethon: auth_key out of range")
	}
	authKey := make([]byte, 256)
	copy(authKey, payload[off:off+256])

	return &sessionStringData{
		DCID:          dcID,
		ServerAddress: serverAddr,
		Port:          port,
		AuthKey:       authKey,
	}, nil
}

// encodePyrogramSession encodes a session in Pyrogram string format.
//
// base64url(dc[1] + api_id[4 BE] + test_mode[1] + authkey[256] + user_id[8 BE] + is_bot[1])
// No version prefix. Total payload: 271 bytes.
func encodePyrogramSession(s *sessionStringData) (string, error) {
	if err := s.validate(); err != nil {
		return "", err
	}

	buf := make([]byte, 0, 271)
	buf = append(buf, byte(s.DCID))

	appIDBuf := make([]byte, 4)
	binary.BigEndian.PutUint32(appIDBuf, uint32(s.AppID))
	buf = append(buf, appIDBuf...)

	if s.TestMode {
		buf = append(buf, 1)
	} else {
		buf = append(buf, 0)
	}

	buf = append(buf, s.AuthKey...)

	uidBuf := make([]byte, 8)
	binary.BigEndian.PutUint64(uidBuf, uint64(s.UserID))
	buf = append(buf, uidBuf...)

	if s.IsBot {
		buf = append(buf, 1)
	} else {
		buf = append(buf, 0)
	}

	encoded := base64.URLEncoding.EncodeToString(buf)
	return trimBase64Pad(encoded), nil
}

// decodePyrogramSession decodes a Pyrogram session string.
//
// Wire format: base64url(dc[1] + api_id[4 BE] + test_mode[1] + authkey[256] + user_id[8 BE] + is_bot[1])
// Total payload: 271 bytes. No version prefix, no legacy variants.
func decodePyrogramSession(str string) (*sessionStringData, error) {
	payload, err := base64.URLEncoding.DecodeString(padBase64(str))
	if err != nil {
		return nil, fmt.Errorf("pyrogram: base64 decode: %w", err)
	}

	if len(payload) != 271 {
		return nil, fmt.Errorf("pyrogram: unexpected payload length %d (expected 271)", len(payload))
	}

	authKey := make([]byte, 256)
	copy(authKey, payload[6:262])

	s := &sessionStringData{
		DCID:     int(payload[0]),
		AppID:    int32(binary.BigEndian.Uint32(payload[1:5])),
		TestMode: payload[5] != 0,
		AuthKey:  authKey,
		UserID:   int64(binary.BigEndian.Uint64(payload[262:270])),
		IsBot:    payload[270] != 0,
	}
	s.fillDefaults()
	return s, nil
}

// padBase64 adds padding to a base64 string.
func padBase64(s string) string {
	switch len(s) % 4 {
	case 2:
		return s + "=="
	case 3:
		return s + "="
	default:
		return s
	}
}

// trimBase64Pad removes trailing = characters.
func trimBase64Pad(s string) string {
	for len(s) > 0 && s[len(s)-1] == '=' {
		s = s[:len(s)-1]
	}
	return s
}

// encodeGramJSSession encodes a session in GramJS string format.
//
// "1" + base64std(dc[1] + addr_len[2 BE] + addr_bytes[variable] + port[2 BE] + authkey[256])
func encodeGramJSSession(s *sessionStringData) (string, error) {
	if err := s.validate(); err != nil {
		return "", err
	}

	addr := []byte(s.ServerAddress)
	if len(addr) > 253 {
		return "", fmt.Errorf("gramjs: address too long (%d bytes)", len(addr))
	}

	buf := make([]byte, 0, 1+2+len(addr)+2+256)
	buf = append(buf, byte(s.DCID))

	addrLen := make([]byte, 2)
	binary.BigEndian.PutUint16(addrLen, uint16(len(addr)))
	buf = append(buf, addrLen...)
	buf = append(buf, addr...)

	portBuf := make([]byte, 2)
	binary.BigEndian.PutUint16(portBuf, uint16(s.Port))
	buf = append(buf, portBuf...)

	buf = append(buf, s.AuthKey...)

	return "1" + base64.StdEncoding.EncodeToString(buf), nil
}

// decodeGramJSSession decodes a GramJS session string.
func decodeGramJSSession(str string) (*sessionStringData, error) {
	if len(str) < 2 || str[0] != '1' {
		return nil, fmt.Errorf("not a GramJS session string")
	}

	payload, err := base64.StdEncoding.DecodeString(str[1:])
	if err != nil {
		return nil, fmt.Errorf("gramjs: base64 decode: %w", err)
	}

	if len(payload) < 5+256 {
		return nil, fmt.Errorf("gramjs: payload too short (%d bytes)", len(payload))
	}

	dcID := int(payload[0])
	addrLen := int(binary.BigEndian.Uint16(payload[1:3]))

	if len(payload) < 3+addrLen+2+256 {
		return nil, fmt.Errorf("gramjs: payload too short for address length %d", addrLen)
	}

	// Standard GramJS stores the server address as a UTF-8 string. Some
	// converters/older variants store it as a 4-byte binary IPv4 instead —
	// render that as dotted-quad rather than decoding the raw bytes as text.
	addrBytes := payload[3 : 3+addrLen]
	var addr string
	if addrLen == 4 {
		addr = fmt.Sprintf("%d.%d.%d.%d", addrBytes[0], addrBytes[1], addrBytes[2], addrBytes[3])
	} else {
		addr = string(addrBytes)
	}
	port := int(binary.BigEndian.Uint16(payload[3+addrLen : 3+addrLen+2]))
	authKey := make([]byte, 256)
	copy(authKey, payload[3+addrLen+2:])

	return &sessionStringData{
		DCID:          dcID,
		ServerAddress: addr,
		Port:          port,
		AuthKey:       authKey,
	}, nil
}

// mtcute format constants.
const (
	mtcuteVersion  = 3 // session version byte
	mtcuteDCVer    = 2 // DC option version byte (current mtcute)
	mtcuteDCVerAlt = 1 // legacy DC option version (older implementations)

	mtcuteFlagHasSelf  uint32 = 1 << 0
	mtcuteFlagTestMode uint32 = 1 << 1
	mtcuteFlagMedia    uint32 = 1 << 2

	mtcuteDCFlagIPv6      byte = 1 << 0
	mtcuteDCFlagMediaOnly byte = 1 << 1
	mtcuteDCFlagTestMode  byte = 1 << 2
)

// encodeMtcuteSession encodes a session in mtcute string format.
//
// base64url(version[1]=3 + flags[4 LE] + dc_option(TL) + [media_dc(TL)] + user_id[8 LE] + is_bot(TL bool) + authkey(TL bytes))
func encodeMtcuteSession(s *sessionStringData) (string, error) {
	if err := s.validate(); err != nil {
		return "", err
	}

	buf := make([]byte, 0, 512)
	buf = append(buf, mtcuteVersion)

	var flags uint32
	if s.UserID != 0 {
		flags |= mtcuteFlagHasSelf
	}
	if s.TestMode {
		flags |= mtcuteFlagTestMode
	}
	flagsBuf := make([]byte, 4)
	binary.LittleEndian.PutUint32(flagsBuf, flags)
	buf = append(buf, flagsBuf...)

	// Primary DC option.
	buf = append(buf, tlBytes(serializeMtcuteDC(s.DCID, s.ServerAddress, s.Port, s.TestMode))...)

	// User fields.
	if s.UserID != 0 {
		uidBuf := make([]byte, 8)
		binary.LittleEndian.PutUint64(uidBuf, uint64(s.UserID))
		buf = append(buf, uidBuf...)
		buf = append(buf, tlBool(s.IsBot)...)
	}

	// Auth key.
	buf = append(buf, tlBytes(s.AuthKey)...)

	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// decodeMtcuteSession decodes an mtcute session string.
func decodeMtcuteSession(str string) (*sessionStringData, error) {
	payload, err := base64.RawURLEncoding.DecodeString(str)
	if err != nil {
		payload, err = base64.URLEncoding.DecodeString(padBase64(str))
		if err != nil {
			return nil, fmt.Errorf("mtcute: base64 decode: %w", err)
		}
	}

	if len(payload) < 5 {
		return nil, fmt.Errorf("mtcute: payload too short (%d bytes)", len(payload))
	}

	off := 0
	if payload[off] != mtcuteVersion {
		return nil, fmt.Errorf("mtcute: unexpected version %d (expected %d)", payload[off], mtcuteVersion)
	}
	off++

	flags := binary.LittleEndian.Uint32(payload[off : off+4])
	off += 4

	hasSelf := flags&mtcuteFlagHasSelf != 0
	hasMedia := flags&mtcuteFlagMedia != 0

	// Primary DC option.
	dcData, n, err := readTLBytes(payload, off)
	if err != nil {
		return nil, fmt.Errorf("mtcute: reading DC option: %w", err)
	}
	off = n

	// Skip media DC option if present.
	if hasMedia {
		_, n, err = readTLBytes(payload, off)
		if err != nil {
			return nil, fmt.Errorf("mtcute: reading media DC option: %w", err)
		}
		off = n
	}

	dcID, addr, port, testMode, err := parseMtcuteDC(dcData)
	if err != nil {
		return nil, fmt.Errorf("mtcute: parsing DC option: %w", err)
	}

	var userID int64
	var isBot bool

	if hasSelf {
		if off+8 > len(payload) {
			return nil, fmt.Errorf("mtcute: payload too short for user_id")
		}
		userID = int64(binary.LittleEndian.Uint64(payload[off : off+8]))
		off += 8

		if off+4 > len(payload) {
			return nil, fmt.Errorf("mtcute: payload too short for is_bot")
		}
		isBot = readTLBool(payload[off : off+4])
		off += 4
	}

	// Auth key.
	authKeyData, _, err := readTLBytes(payload, off)
	if err != nil {
		return nil, fmt.Errorf("mtcute: reading auth key: %w", err)
	}

	if len(authKeyData) != 256 {
		return nil, fmt.Errorf("mtcute: auth_key must be 256 bytes, got %d", len(authKeyData))
	}

	authKey := make([]byte, 256)
	copy(authKey, authKeyData)

	return &sessionStringData{
		DCID:          dcID,
		ServerAddress: addr,
		Port:          port,
		AuthKey:       authKey,
		TestMode:      testMode,
		UserID:        userID,
		IsBot:         isBot,
	}, nil
}

func serializeMtcuteDC(dcID int, ip string, port int, testMode bool) []byte {
	buf := make([]byte, 0, 64)
	buf = append(buf, mtcuteDCVer) // version
	buf = append(buf, byte(dcID))  // dcId

	var dcFlags byte
	if isIPv6(ip) {
		dcFlags |= mtcuteDCFlagIPv6
	}
	if testMode {
		dcFlags |= mtcuteDCFlagTestMode
	}
	buf = append(buf, dcFlags)
	buf = append(buf, tlBytes([]byte(ip))...)

	portBuf := make([]byte, 4)
	binary.LittleEndian.PutUint32(portBuf, uint32(port))
	buf = append(buf, portBuf...)

	return buf
}

func parseMtcuteDC(data []byte) (dcID int, addr string, port int, testMode bool, err error) {
	if len(data) < 3 {
		return 0, "", 0, false, fmt.Errorf("DC option too short (%d bytes)", len(data))
	}

	off := 0
	ver := data[off]
	if ver != mtcuteDCVer && ver != mtcuteDCVerAlt {
		return 0, "", 0, false, fmt.Errorf("unexpected DC option version %d", ver)
	}
	off++

	dcID = int(data[off])
	off++

	dcFlags := data[off]
	off++
	testMode = dcFlags&mtcuteDCFlagTestMode != 0

	ipData, n, err := readTLBytes(data, off)
	if err != nil {
		return 0, "", 0, false, fmt.Errorf("reading IP: %w", err)
	}
	addr = string(ipData)
	off = n

	if off+4 > len(data) {
		return 0, "", 0, false, fmt.Errorf("DC option too short for port")
	}
	port = int(binary.LittleEndian.Uint32(data[off : off+4]))

	return dcID, addr, port, testMode, nil
}

// encodeMTKrutoSession encodes a session in MTKruto string format.
//
// base64url(rleEncode(TL_string(dc) + TL_bytes(authkey) + int32(apiId) LE + byte(isBot) + int64(userId) LE))
//
// The dc string is formatted as "<dcID>" or "<dcID>-test" for test mode.
func encodeMTKrutoSession(s *sessionStringData) (string, error) {
	if err := s.validate(); err != nil {
		return "", err
	}

	dc := strconv.Itoa(s.DCID)
	if s.TestMode {
		dc += "-test"
	}

	buf := make([]byte, 0, 512)
	buf = append(buf, tlBytes([]byte(dc))...)
	buf = append(buf, tlBytes(s.AuthKey)...)

	apiIDBuf := make([]byte, 4)
	binary.LittleEndian.PutUint32(apiIDBuf, uint32(s.AppID))
	buf = append(buf, apiIDBuf...)

	if s.IsBot {
		buf = append(buf, 1)
	} else {
		buf = append(buf, 0)
	}

	uidBuf := make([]byte, 8)
	binary.LittleEndian.PutUint64(uidBuf, uint64(s.UserID))
	buf = append(buf, uidBuf...)

	encoded := rleEncode(buf)
	return base64.RawURLEncoding.EncodeToString(encoded), nil
}

// decodeMTKrutoSession decodes an MTKruto session string.
func decodeMTKrutoSession(str string) (*sessionStringData, error) {
	raw, err := base64.RawURLEncoding.DecodeString(str)
	if err != nil {
		raw, err = base64.URLEncoding.DecodeString(padBase64(str))
		if err != nil {
			return nil, fmt.Errorf("mtkruto: base64 decode: %w", err)
		}
	}

	data := rleDecode(raw)

	off := 0

	// DC string.
	dcBytes, n, err := readTLBytes(data, off)
	if err != nil {
		return nil, fmt.Errorf("mtkruto: reading dc: %w", err)
	}
	off = n
	dcStr := string(dcBytes)

	// Auth key.
	authKeyBytes, n, err := readTLBytes(data, off)
	if err != nil {
		return nil, fmt.Errorf("mtkruto: reading auth key: %w", err)
	}
	off = n

	if len(authKeyBytes) != 256 {
		return nil, fmt.Errorf("mtkruto: auth_key must be 256 bytes, got %d", len(authKeyBytes))
	}
	authKey := make([]byte, 256)
	copy(authKey, authKeyBytes)

	var session sessionStringData
	session.AuthKey = authKey

	// Parse DC string: "2" or "2-test".
	testMode := false
	dcNum := dcStr
	if idx := strings.Index(dcStr, "-test"); idx >= 0 {
		testMode = true
		dcNum = dcStr[:idx]
	}
	// Also handle "-Test" or negative-style.
	dcNum = strings.TrimSuffix(dcNum, "-Test")
	dcID, err := strconv.Atoi(dcNum)
	if err != nil {
		return nil, fmt.Errorf("mtkruto: invalid DC string %q: %w", dcStr, err)
	}
	session.DCID = dcID
	session.TestMode = testMode

	// apiId (4 bytes LE) — may be absent in older sessions.
	if off+4 <= len(data) {
		session.AppID = int32(binary.LittleEndian.Uint32(data[off : off+4]))
		off += 4
	}

	// isBot (1 byte).
	if off < len(data) {
		session.IsBot = data[off] != 0
		off++
	}

	// userId (8 bytes LE).
	if off+8 <= len(data) {
		session.UserID = int64(binary.LittleEndian.Uint64(data[off : off+8]))
	}

	session.fillDefaults()

	return &session, nil
}

// gogram session format constants.
const (
	gogramPrefix       = "1BvE"
	gogramPrefixLegacy = "1BvX"
	gogramSeparator    = ":_:"
	gogramLegacySep    = "::"
)

// gogramSession is the JSON structure of a modern gogram string session.
type gogramSession struct {
	AuthKey     []byte `json:"key,omitempty"`
	AuthKeyHash []byte `json:"hash,omitempty"`
	DcID        int    `json:"dc_id,omitempty"`
	IPAddr      string `json:"ip_addr,omitempty"`
	AppID       int32  `json:"app_id,omitempty"`
}

// encodeGogramSession encodes a session in gogram string format.
//
// Modern: "1BvE" + base64RawURL(json({key, hash, dc_id, ip_addr, app_id}))
func encodeGogramSession(s *sessionStringData) (string, error) {
	if err := s.validate(); err != nil {
		return "", err
	}

	// Compute auth key hash (SHA-1 of auth key, first 8 bytes used as ID).
	hash := authKeyHash(s.AuthKey)

	gs := gogramSession{
		AuthKey:     s.AuthKey,
		AuthKeyHash: hash,
		DcID:        s.DCID,
		IPAddr:      s.ServerAddress,
		AppID:       s.AppID,
	}

	data, err := json.Marshal(gs)
	if err != nil {
		return "", fmt.Errorf("gogram: json marshal: %w", err)
	}

	return gogramPrefix + base64.RawURLEncoding.EncodeToString(data), nil
}

// decodeGogramSession decodes a gogram session string (modern and legacy).
func decodeGogramSession(str string) (*sessionStringData, error) {
	if strings.HasPrefix(str, gogramPrefix) {
		return decodeGogramModern(str)
	}
	if strings.HasPrefix(str, gogramPrefixLegacy) {
		return decodeGogramLegacy(str)
	}
	return nil, fmt.Errorf("not a gogram session string")
}

func decodeGogramModern(str string) (*sessionStringData, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(str[len(gogramPrefix):])
	if err != nil {
		return nil, fmt.Errorf("gogram: base64 decode: %w", err)
	}

	var gs gogramSession
	if err := json.Unmarshal(decoded, &gs); err != nil {
		return nil, fmt.Errorf("gogram: json unmarshal: %w", err)
	}

	if len(gs.AuthKey) != 256 {
		return nil, fmt.Errorf("gogram: auth_key must be 256 bytes, got %d", len(gs.AuthKey))
	}

	s := &sessionStringData{
		AuthKey:       gs.AuthKey,
		DCID:          gs.DcID,
		ServerAddress: gs.IPAddr,
		AppID:         gs.AppID,
	}
	s.fillDefaults()
	return s, nil
}

func decodeGogramLegacy(str string) (*sessionStringData, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(str[len(gogramPrefixLegacy):])
	if err != nil {
		return nil, fmt.Errorf("gogram: legacy base64 decode: %w", err)
	}

	decodedStr := string(decoded)
	split := strings.Split(decodedStr, gogramSeparator)
	if len(split) != 5 {
		split = strings.Split(decodedStr, gogramLegacySep)
	}
	if len(split) != 5 {
		return nil, fmt.Errorf("gogram: legacy session has %d fields (expected 5)", len(split))
	}

	authKey := []byte(split[0])
	if len(authKey) != 256 {
		return nil, fmt.Errorf("gogram: auth_key must be 256 bytes, got %d", len(authKey))
	}

	dcID, err := strconv.Atoi(split[3])
	if err != nil {
		return nil, fmt.Errorf("gogram: invalid DC ID %q: %w", split[3], err)
	}

	appID, err := strconv.ParseInt(split[4], 10, 32)
	if err != nil {
		return nil, fmt.Errorf("gogram: invalid app ID %q: %w", split[4], err)
	}

	s := &sessionStringData{
		AuthKey:       authKey,
		ServerAddress: split[2],
		DCID:          dcID,
		AppID:         int32(appID),
	}
	s.fillDefaults()
	return s, nil
}

// authKeyHash returns the SHA-1 hash of the auth key (used by gogram/gotd).
func authKeyHash(authKey []byte) []byte {
	h := sha1.Sum(authKey) //nolint:gosec // Telegram auth key hash, not security-critical
	return h[:]
}

// encodeGotgprotoSession encodes a session in gotgproto string format.
//
// The format is base64std(json(gotgprotoSession)), where gotgprotoSession
// wraps gotd's session data:
//
//	{
//	  "Version": 1,
//	  "Data": base64(json({Version: 1, Data: {DC, Addr, AuthKey, AuthKeyID, Salt, Config}}))
//	}
func encodeGotgprotoSession(s *sessionStringData) (string, error) {
	if err := s.validate(); err != nil {
		return "", err
	}

	addr := s.ServerAddress
	if s.Port > 0 {
		addr = net.JoinHostPort(s.ServerAddress, strconv.Itoa(s.Port))
	}

	keyID := authKeyHash(s.AuthKey)[12:] // last 8 bytes of SHA-1

	// Inner: gotd session.Data JSON.
	innerData := map[string]any{
		"Config": map[string]any{
			"TestMode": s.TestMode,
		},
		"DC":        s.DCID,
		"Addr":      addr,
		"AuthKey":   s.AuthKey,
		"AuthKeyID": keyID,
		"Salt":      0,
	}

	innerJSON, err := json.Marshal(map[string]any{
		"Version": 1,
		"Data":    innerData,
	})
	if err != nil {
		return "", fmt.Errorf("gotgproto: marshal inner: %w", err)
	}

	// Outer: gotgproto storage.Session. Data is raw nested JSON, not
	// base64 — json.RawMessage prevents []byte from being base64-encoded.
	outer, err := json.Marshal(map[string]any{
		"Version": 1,
		"Data":    json.RawMessage(innerJSON),
	})
	if err != nil {
		return "", fmt.Errorf("gotgproto: marshal outer: %w", err)
	}

	return base64.StdEncoding.EncodeToString(outer), nil
}

// decodeGotgprotoSession decodes a gotgproto session string.
//
// Handles both the current format (Version + Data wrapping gotd JSON) and
// older formats where the JSON directly contains DCID, AuthKey, etc.
func decodeGotgprotoSession(str string) (*sessionStringData, error) {
	raw, err := base64.StdEncoding.DecodeString(str)
	if err != nil {
		raw, err = base64.RawURLEncoding.DecodeString(str)
		if err != nil {
			return nil, fmt.Errorf("gotgproto: base64 decode: %w", err)
		}
	}

	// Parse the outer JSON as a generic map to handle multiple versions.
	var outer map[string]json.RawMessage
	if err := json.Unmarshal(raw, &outer); err != nil {
		return nil, fmt.Errorf("gotgproto: json unmarshal: %w", err)
	}

	// Try to extract the inner data. Supports multiple formats:
	//   1. Data is a base64 string → decode → unwrap inner Version/Data.
	//   2. Data is a raw JSON object with Version/Data envelope → unwrap.
	//   3. Data is a raw JSON object with direct fields → use as-is.
	//   4. Fields are directly in the outer JSON (very old format).
	var dataMap map[string]json.RawMessage

	if dataRaw, ok := outer["Data"]; ok {
		// Case 1: Data is a base64-encoded JSON string.
		var dataB64 string
		if err := json.Unmarshal(dataRaw, &dataB64); err == nil {
			innerBytes, err := base64.StdEncoding.DecodeString(dataB64)
			if err != nil {
				return nil, fmt.Errorf("gotgproto: decode inner data: %w", err)
			}

			var innerWrapper map[string]json.RawMessage
			if err := json.Unmarshal(innerBytes, &innerWrapper); err != nil {
				return nil, fmt.Errorf("gotgproto: unmarshal inner wrapper: %w", err)
			}

			if innerData, ok := innerWrapper["Data"]; ok {
				if err := json.Unmarshal(innerData, &dataMap); err != nil {
					return nil, fmt.Errorf("gotgproto: unmarshal inner Data: %w", err)
				}
			} else {
				dataMap = innerWrapper
			}
		} else {
			// Case 2/3: Data is a raw JSON object.
			var innerWrapper map[string]json.RawMessage
			if err := json.Unmarshal(dataRaw, &innerWrapper); err != nil {
				dataMap = outer // Case 4: fall back to outer map.
			} else if innerData, ok := innerWrapper["Data"]; ok {
				// Case 2: unwrap the Version/Data envelope.
				if err := json.Unmarshal(innerData, &dataMap); err != nil {
					dataMap = innerWrapper
				}
			} else {
				// Case 3: direct fields in Data object.
				dataMap = innerWrapper
			}
		}
	} else {
		dataMap = outer
	}

	s := &sessionStringData{}

	// DC.
	if v, ok := dataMap["DC"]; ok {
		json.Unmarshal(v, &s.DCID)
	}
	if v, ok := dataMap["DcId"]; ok {
		json.Unmarshal(v, &s.DCID)
	}
	if v, ok := dataMap["dc"]; ok {
		json.Unmarshal(v, &s.DCID)
	}

	// Addr (may be "host:port" or separate fields).
	if v, ok := dataMap["Addr"]; ok {
		var addr string
		json.Unmarshal(v, &addr)
		s.ServerAddress, s.Port = splitAddr(addr)
	}
	if v, ok := dataMap["ServerAddress"]; ok {
		var addr string
		json.Unmarshal(v, &addr)
		s.ServerAddress, s.Port = splitAddr(addr)
	}

	// AuthKey.
	if v, ok := dataMap["AuthKey"]; ok {
		json.Unmarshal(v, &s.AuthKey)
	}
	if v, ok := dataMap["authKey"]; ok {
		json.Unmarshal(v, &s.AuthKey)
	}

	// TestMode.
	if v, ok := dataMap["Config"]; ok {
		var cfg struct {
			TestMode bool `json:"TestMode"`
		}
		json.Unmarshal(v, &cfg)
		s.TestMode = cfg.TestMode
	}

	// UserID.
	if v, ok := dataMap["UserID"]; ok {
		json.Unmarshal(v, &s.UserID)
	}
	if v, ok := dataMap["UserId"]; ok {
		json.Unmarshal(v, &s.UserID)
	}

	s.fillDefaults()
	if s.AuthKey == nil || len(s.AuthKey) != 256 {
		return nil, fmt.Errorf("gotgproto: auth_key must be 256 bytes, got %d", len(s.AuthKey))
	}

	return s, nil
}

// splitAddr splits a "host:port" address into its components.
func splitAddr(addr string) (host string, port int) {
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return addr, 0
	}
	p, _ := strconv.Atoi(portStr)
	return host, p
}

// MTGO session string format.
//
// Wire format:
//
//	MTGO<version>.<base64url(payload)>
//
// The version 1 payload is a compact binary sequence of varint-prefixed
// fields followed by the fixed-size authorization key:
//
//	version  u8     = 1
//	flags    u8     bit0 = test mode, bit1 = is bot; other bits must be 0
//	user_id  varint Telegram user or bot ID (> 0)
//	phone    varint byte length + UTF-8 bytes (0..64; empty for bots)
//	auth_key 256 bytes
//	api_id   varint (> 0)
//	api_hash varint byte length + 16 raw bytes (32 hex chars on the API)
//	dc_id    varint (1..255)
//
// Unknown flag bits and unknown versions fail closed so future revisions
// (e.g. MTGO2) can add fields without ambiguity.
const (
	mtgoPrefix      = "MTGO"
	mtgoVersion     = 1
	mtgoFlagTest    = 1 << 0
	mtgoFlagBot     = 1 << 1
	mtgoKnownFlags  = mtgoFlagTest | mtgoFlagBot
	mtgoMaxPhone    = 64
	mtgoMaxPayload  = 1024
	mtgoHashBytes   = 16
	mtgoHashHexSize = 32
	mtgoMaxInt53    = 1<<53 - 1
)

// encodeMTGOSession encodes a session in the native mtgo MTGO1 string format.
//
// Unlike the legacy formats, the MTGO1 payload also carries the API hash and,
// for user accounts, the phone number, so the result is fully self-contained.
// APIHash must be the 32-character hex API hash from my.telegram.org.
func encodeMTGOSession(s *sessionStringData) (string, error) {
	if s == nil {
		return "", fmt.Errorf("mtgo: nil session")
	}
	if len(s.AuthKey) != 256 {
		return "", fmt.Errorf("mtgo: auth_key must be 256 bytes, got %d", len(s.AuthKey))
	}
	if s.UserID <= 0 || s.UserID > mtgoMaxInt53 {
		return "", fmt.Errorf("mtgo: invalid user_id %d", s.UserID)
	}
	if s.DCID < 1 || s.DCID > 255 {
		return "", fmt.Errorf("mtgo: invalid dc_id %d", s.DCID)
	}
	if s.AppID <= 0 {
		return "", fmt.Errorf("mtgo: invalid api_id %d", s.AppID)
	}
	if len(s.APIHash) != mtgoHashHexSize {
		return "", fmt.Errorf("mtgo: api_hash must be %d hex characters, got %d", mtgoHashHexSize, len(s.APIHash))
	}
	apiHash, err := hex.DecodeString(s.APIHash)
	if err != nil {
		return "", fmt.Errorf("mtgo: invalid api_hash: %w", err)
	}
	if len(s.PhoneNumber) > mtgoMaxPhone {
		return "", fmt.Errorf("mtgo: phone number exceeds %d bytes", mtgoMaxPhone)
	}
	if !utf8.ValidString(s.PhoneNumber) {
		return "", fmt.Errorf("mtgo: phone number is not valid UTF-8")
	}

	flags := byte(0)
	if s.TestMode {
		flags |= mtgoFlagTest
	}
	if s.IsBot {
		flags |= mtgoFlagBot
	}

	buf := make([]byte, 0, mtgoMaxPayload)
	buf = append(buf, mtgoVersion, flags)
	buf = binary.AppendUvarint(buf, uint64(s.UserID))
	buf = binary.AppendUvarint(buf, uint64(len(s.PhoneNumber)))
	buf = append(buf, s.PhoneNumber...)
	buf = append(buf, s.AuthKey...)
	buf = binary.AppendUvarint(buf, uint64(s.AppID))
	buf = binary.AppendUvarint(buf, uint64(len(apiHash)))
	buf = append(buf, apiHash...)
	buf = binary.AppendUvarint(buf, uint64(s.DCID))
	if len(buf) > mtgoMaxPayload {
		return "", fmt.Errorf("mtgo: payload exceeds %d bytes", mtgoMaxPayload)
	}
	return mtgoPrefix + strconv.Itoa(mtgoVersion) + "." + base64.RawURLEncoding.EncodeToString(buf), nil
}

// decodeMTGOSession decodes a native mtgo MTGO1 session string. The MTGO prefix
// and version are validated; unsupported versions fail closed.
func decodeMTGOSession(str string) (*sessionStringData, error) {
	version, payload, ok := splitMTGOPrefix(str)
	if !ok {
		return nil, fmt.Errorf("mtgo: invalid session string: missing %s<version>. prefix", mtgoPrefix)
	}
	if version != mtgoVersion {
		return nil, fmt.Errorf("mtgo: unsupported session version %s%d (supported: %s%d)",
			mtgoPrefix, version, mtgoPrefix, mtgoVersion)
	}
	data, err := base64.RawURLEncoding.Strict().DecodeString(payload)
	if err != nil {
		return nil, fmt.Errorf("mtgo: base64 decode: %w", err)
	}
	if len(data) == 0 || len(data) > mtgoMaxPayload {
		return nil, fmt.Errorf("mtgo: invalid payload size %d", len(data))
	}

	d := mtgoDecoder{data: data}
	if v, err := d.byte(); err != nil || v != mtgoVersion {
		return nil, fmt.Errorf("mtgo: invalid version byte")
	}
	flags, err := d.byte()
	if err != nil {
		return nil, fmt.Errorf("mtgo: truncated payload: %w", err)
	}
	if flags&^mtgoKnownFlags != 0 {
		return nil, fmt.Errorf("mtgo: unknown flags 0x%02x", flags&^mtgoKnownFlags)
	}
	userID, err := d.uvarint()
	if err != nil {
		return nil, err
	}
	if userID == 0 || userID > mtgoMaxInt53 {
		return nil, fmt.Errorf("mtgo: invalid user_id %d", userID)
	}
	phone, err := d.bytes()
	if err != nil {
		return nil, err
	}
	if len(phone) > mtgoMaxPhone || !utf8.Valid(phone) {
		return nil, fmt.Errorf("mtgo: invalid phone number")
	}
	authKey, err := d.take(256)
	if err != nil {
		return nil, err
	}
	apiID, err := d.uvarint()
	if err != nil {
		return nil, err
	}
	if apiID == 0 || apiID > math.MaxInt32 {
		return nil, fmt.Errorf("mtgo: invalid api_id %d", apiID)
	}
	apiHash, err := d.bytes()
	if err != nil {
		return nil, err
	}
	if len(apiHash) != mtgoHashBytes {
		return nil, fmt.Errorf("mtgo: invalid api_hash length %d", len(apiHash))
	}
	dcID, err := d.uvarint()
	if err != nil {
		return nil, err
	}
	if dcID < 1 || dcID > 255 {
		return nil, fmt.Errorf("mtgo: invalid dc_id %d", dcID)
	}
	if d.off != len(data) {
		return nil, fmt.Errorf("mtgo: trailing data after payload (%d bytes)", len(data)-d.off)
	}

	s := &sessionStringData{
		DCID:        int(dcID),
		AuthKey:     authKey,
		AppID:       int32(apiID),
		TestMode:    flags&mtgoFlagTest != 0,
		UserID:      int64(userID),
		IsBot:       flags&mtgoFlagBot != 0,
		APIHash:     hex.EncodeToString(apiHash),
		PhoneNumber: string(phone),
	}
	s.fillDefaults()
	return s, nil
}

// splitMTGOPrefix parses the "MTGO<digits>." header and returns the version
// and the remaining payload. It reports ok=false unless the string starts
// with "MTGO" followed by a canonical (no leading zeros) decimal version
// number and a dot.
func splitMTGOPrefix(s string) (version int, payload string, ok bool) {
	if !strings.HasPrefix(s, mtgoPrefix) {
		return 0, "", false
	}
	rest := s[len(mtgoPrefix):]
	dot := strings.IndexByte(rest, '.')
	if dot <= 0 {
		return 0, "", false
	}
	digits := rest[:dot]
	for _, c := range digits {
		if c < '0' || c > '9' {
			return 0, "", false
		}
	}
	version, err := strconv.Atoi(digits)
	if err != nil || strconv.Itoa(version) != digits {
		return 0, "", false
	}
	return version, rest[dot+1:], true
}

type mtgoDecoder struct {
	data []byte
	off  int
}

func (d *mtgoDecoder) byte() (byte, error) {
	if d.off >= len(d.data) {
		return 0, fmt.Errorf("mtgo: truncated payload")
	}
	v := d.data[d.off]
	d.off++
	return v, nil
}

func (d *mtgoDecoder) uvarint() (uint64, error) {
	v, n := binary.Uvarint(d.data[d.off:])
	if n <= 0 {
		return 0, fmt.Errorf("mtgo: invalid varint")
	}
	d.off += n
	return v, nil
}

func (d *mtgoDecoder) take(n int) ([]byte, error) {
	if n < 0 || len(d.data)-d.off < n {
		return nil, fmt.Errorf("mtgo: truncated payload")
	}
	v := d.data[d.off : d.off+n]
	d.off += n
	return v, nil
}

// bytes reads a varint length-prefixed byte string.
func (d *mtgoDecoder) bytes() ([]byte, error) {
	n, err := d.uvarint()
	if err != nil {
		return nil, err
	}
	if n > mtgoMaxPayload {
		return nil, fmt.Errorf("mtgo: field length %d exceeds maximum", n)
	}
	return d.take(int(n))
}
