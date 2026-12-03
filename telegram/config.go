package telegram

import (
	"context"
	"net"
	"time"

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
	// mtcute, or other supported formats; auto-detected via
	// session-converter). The client decodes it internally during
	// initialization; errors are returned from Connect/Start.
	//
	// The native MTGO1 format (MTGO1.<payload>) is self-contained: it also
	// carries the API hash and phone number, so APIID/APIHash need not be
	// passed alongside it.
	//
	// Set this field directly with the session string. Use the tgconv CLI
	// or the session-converter Go package to convert between formats:
	//
	//   https://github.com/mtgo-labs/session-converter
	//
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
	// messages. Individual methods can override these per-call.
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
