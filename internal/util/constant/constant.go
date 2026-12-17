package constant

const (
	Kind0 int = 0
)

const (
	EventContent int = 0
)

const (
	APIPathWalletAgreement = "v1/agreement/wallet"

	NostrEventTypeUserDeactivate = "user_deactivate"
)

const (
	UserStatusInactive   = "inactive"
	UserStatusActive     = "active"
	UserStatusDisabled   = "disabled"
	UserStatusTerminated = "terminated"
)

const (
	// HTTP Headers
	HeaderTraceID     = "Trace-Id"
	HeaderRootTraceID = "Root-Trace-Id"
	HeaderUserAgent   = "User-Agent"
	HeaderPubkey      = "pubkey"
	HeaderDeviceID    = "device-id"
	HeaderContentEK   = "x-content-ek" // encrypted transport: AES key wrapped by NIP-44

	// OpenTelemetry Keys
	OtelTraceIDKey     = "trace.id"
	OtelRootTraceIDKey = "span.id"
)

// ========== Group Bot ==========
const (
	DefaultGroupBotPubkey = "9eaba1f0aff5ec12064ee5b6e7a6b4439486385081b69dc026ed87164ea1b334" // placeholder used when Basic.GroupBotPubkey is empty; no bot uses this key
	NostrPubkeyHexLength  = 64                                                                 // hexadecimal length of a nostr public key
)

// ========== Legacy group QR-code join (GET /api/v1/group/join) protection ==========
const (
	// RedisJoinRatePubkeyPrefix is the set of distinct groups a pubkey tried to join in one hour; key = prefix + pubkey + ":" + hour index
	RedisJoinRatePubkeyPrefix = "moss:group:join:rate:pk:"
	// JoinRateWindowSeconds is the counting window (bucketed by whole hours)
	JoinRateWindowSeconds int64 = 3600
	// DefaultJoinRatePerPubkeyHourly is the maximum number of distinct groups one pubkey may try to join per hour
	// (the same value as the join rate limit of Mosavi-Group-Service)
	DefaultJoinRatePerPubkeyHourly = 10
	// JoinQRCodeTTLSeconds is the validity of a join QR code (seconds): 7 days, the same as Mosavi-Group-Service
	JoinQRCodeTTLSeconds int64 = 7 * 24 * 3600
	// JoinQRCodeMaxFutureSkewSeconds is how far createdAt may be ahead of the server time (tolerates an inviter device clock running fast).
	// Anything further ahead is rejected: otherwise an inviter could sign a QR code with createdAt far in the future and defeat the 7-day validity.
	JoinQRCodeMaxFutureSkewSeconds int64 = 600
)
