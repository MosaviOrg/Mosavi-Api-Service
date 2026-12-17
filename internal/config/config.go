package config

import (
	"encoding/hex"
	"fmt"
	"os"
	"strings"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/constant"
	"github.com/spf13/viper"
)

var EnvConfig = Env{}

type Env struct {
	Sql            DB
	MosaviGroupDB  MosaviGroupDB
	MosaviUserDB   MosaviUserDB // user profile backfill (schema: mosavi_user)
	Redis          Redis
	Basic          Basic
	Slack          Slack
	Cms            Cms
	Relays         Relays
	Wallet         Wallet
	PostHog        PostHog
	ChannelService ChannelService // thin proxy calling the channel service internal API
	GatewayStats   GatewayStats   // retention of the gateway statistics table
}

// DefaultGatewayStatsRetentionDays is the retention of the gateway statistics table when [GatewayStats] RetentionDays
// is not set.
const DefaultGatewayStatsRetentionDays = 150

// GatewayStats configures the daily purge of the gateway statistics table user_daily_identity_first_stats (schema
// Sql.GatewayPath), which Mosavi-Gateway-Service fills with one row per user and day.
type GatewayStats struct {
	// RetentionDays is how many days of rows are kept (today included); older rows are deleted once after start-up
	// and then every day at 04:30 UTC+9. Unset: DefaultGatewayStatsRetentionDays. 0: no purge, rows are kept.
	// Negative: start-up error.
	RetentionDays *int
}

// GetRetentionDays returns the retention in days; 0 means the purge is off.
func (g GatewayStats) GetRetentionDays() (int, error) {
	if g.RetentionDays == nil {
		return DefaultGatewayStatsRetentionDays, nil
	}
	if *g.RetentionDays < 0 {
		return 0, fmt.Errorf("GatewayStats.RetentionDays must be 0 (no purge) or more, got %d", *g.RetentionDays)
	}
	return *g.RetentionDays, nil
}

type Basic struct {
	Env string
	// LogLevel is the minimum log level: debug, info, warn or error. Empty: info for release, debug otherwise.
	// The environment variable LOG_LEVEL overrides it.
	LogLevel string
	// LogFormat is the log line format: json or console. Empty: json for release, console otherwise.
	LogFormat         string
	HttpAddress       string
	FeedbackLimit     int
	GroupMemberLimit  int
	MosaviServiceNsec string // server private key for encrypted transport (hexadecimal)
	ChatInboxPageSize int    // channels per page of the channel inbox; <=0 uses the default 100
	GroupBotPubkey    string // nostr public key of the group chat bot (64 hexadecimal characters); when empty it is the placeholder constant.DefaultGroupBotPubkey, read it with GetGroupBotPubkey()

	// TrustedServicePubkeys are the public keys of backend services (the Pubkey header the gateway verified, or that the service
	// signs with when it calls this service directly) that may query group members / the groups of another user on behalf of users.
	// Relays.MossApiRequestPubkey is always trusted and does not need to be repeated here; list only additional services
	// (for example the call service's [moss] apiRequestPubkey).
	TrustedServicePubkeys []string
	// JoinRateLimitDisabled turns off the join rate limit of GET /api/v1/group/join. Default false = limit enabled.
	JoinRateLimitDisabled bool
	// JoinRateLimitPerPubkeyHourly is the maximum number of distinct groups one pubkey may try to join per hour through
	// GET /api/v1/group/join. 0 = default (constant.DefaultJoinRatePerPubkeyHourly), negative = unlimited.
	JoinRateLimitPerPubkeyHourly int
}

// GetJoinRatePerPubkeyHourly returns the maximum number of distinct groups one pubkey may try to join per hour; <= 0 means unlimited
func (b Basic) GetJoinRatePerPubkeyHourly() int {
	if b.JoinRateLimitPerPubkeyHourly == 0 {
		return constant.DefaultJoinRatePerPubkeyHourly
	}
	return b.JoinRateLimitPerPubkeyHourly
}

// IsTrustedServicePubkey reports whether pubkey is the public key of a trusted backend service (case-insensitive).
// Sources: Relays.MossApiRequestPubkey + Basic.TrustedServicePubkeys. An empty string is never trusted.
func (e Env) IsTrustedServicePubkey(pubkey string) bool {
	pubkey = strings.TrimSpace(pubkey)
	if pubkey == "" {
		return false
	}
	if v := strings.TrimSpace(e.Relays.MossApiRequestPubkey); v != "" && strings.EqualFold(v, pubkey) {
		return true
	}
	for _, v := range e.Basic.TrustedServicePubkeys {
		if v = strings.TrimSpace(v); v != "" && strings.EqualFold(v, pubkey) {
			return true
		}
	}
	return false
}

// GetGroupBotPubkey returns the nostr public key of the group chat bot (delivered to clients by GetGroupBotInfo):
// Basic.GroupBotPubkey from env takes precedence; when not configured it is constant.DefaultGroupBotPubkey, a placeholder
// that belongs to no running bot. The bot differs per deployment; every deployment configures its own public key in env.
//
// When it is configured but is not 64 hexadecimal characters, an error is returned instead of falling back: falling back would deliver the placeholder key to clients,
// which is harder to notice than a startup failure.
func (b Basic) GetGroupBotPubkey() (string, error) {
	v := strings.ToLower(strings.TrimSpace(b.GroupBotPubkey))
	if v == "" {
		return constant.DefaultGroupBotPubkey, nil
	}
	if len(v) != constant.NostrPubkeyHexLength {
		return "", fmt.Errorf("Basic.GroupBotPubkey must be %d characters long, got %d", constant.NostrPubkeyHexLength, len(v))
	}
	if _, err := hex.DecodeString(v); err != nil {
		return "", fmt.Errorf("Basic.GroupBotPubkey is not hexadecimal: %w", err)
	}
	return v, nil
}

type Relays struct {
	MossApiRequestPubkey string
	MossApiRequestPrikey string
	MossRelays           []string
}

type Wallet struct {
	WalletBaseUrl string
}

type PostHog struct {
	BaseURL   string
	ApiKey    string
	ProjectID string
}

// ChannelService is the base URL of the channel service internal API (outbound calls of the thin proxy).
// An empty BaseUrl means not configured; proxy calls then return the Mosavi-Api-Service upstream error code.
type ChannelService struct {
	BaseUrl string
}

func (b *Basic) IsRelease() bool {
	return b.Env == "release"
}

func (b *Basic) IsDebug() bool {
	return b.Env == "debug"
}

func (b *Basic) IsTest() bool {
	return b.Env == "test"
}

type DB struct {
	Host     string
	User     string
	Password string
	Name     string
	Path     string
	Port     string
	SSLMode  string
	Timezone string

	// RelayPath is the schema that holds the event table of nostr-relay (same database as Path, different schema).
	//
	// This service has several raw SQL statements that read the relay event table across schemas (see
	// internal/repo/disappearing_message.go). The schema name used to be hard-coded as relay,
	// which only fits a relay whose connection string uses search_path=relay; a deployment that keeps the table
	// in another schema made those queries point at a schema that does not exist.
	//
	// When empty it falls back to relay, keeping the current mosavi behaviour unchanged.
	RelayPath string

	// ChannelPath is the schema that holds the tables of the channel service (Mosavi-Channel-Service) (same database as Path, different schema).
	//
	// The raw SQL for channel message aggregation / sync reads channel_members and channels across schemas (see
	// internal/repo/chat_inbox.go and chat_message.go). It used to be hard-coded as mosavi_channel,
	// which does not fit a deployment that uses another schema name.
	//
	// When empty it falls back to mosavi_channel, keeping the current mosavi behaviour unchanged.
	ChannelPath string

	// GatewayPath is the schema that holds the gateway (Mosavi-Gateway-Service) statistics table user_daily_identity_first_stats (same database as Path, different schema).
	//
	// The raw SQL for DAU / WAU / MAU statistics reads that table across schemas (see internal/repo/daily_user_metric.go).
	// It used to be hard-coded as gateway, which does not fit a deployment that uses another schema name.
	//
	// When empty it falls back to gateway, keeping the current mosavi behaviour unchanged.
	GatewayPath string
}

type MosaviGroupDB struct {
	Host     string
	User     string
	Password string
	Name     string
	Path     string
	Port     string
	SSLMode  string
	Timezone string
}

// MosaviUserDB points at the mosavi_user schema (same database as Sql, different schema),
// used for the user profile tables user_profile / profile_migration_state.
type MosaviUserDB struct {
	Host     string
	User     string
	Password string
	Name     string
	Path     string
	Port     string
	SSLMode  string
	Timezone string
}

type Redis struct {
	Host     string
	Port     string
	Password string
	DB       int
	TLS      bool
}

type Slack struct {
	// used for sending monitoring content
	WebhooksBaseUrl string
	// dedicated alert channel
	AlertWebhooksBaseUrl string
}

// Cms API handling
type Cms struct {
	MossVersionUpdateUrl string
}

func init() {
	viper.SetConfigName("env")
	viper.SetConfigType("toml")
	viper.AddConfigPath(".")
}

// NewEnv reads the configuration. There are two sources, in priority order:
//
//  1. The ENV_CONTENTS environment variable (JSON).
//     Injected into the container environment by the deployment platform.
//     Changing the configuration does not require rebuilding the image, and the image itself contains no environment-specific content.
//  2. env.toml (TOML) in the working directory.
//     Provided as a file at build or deploy time.
//
// When ENV_CONTENTS is not injected, source 2 is used and the behaviour is exactly the same as before this change.
func NewEnv() Env {
	if contents := strings.TrimSpace(os.Getenv("ENV_CONTENTS")); contents != "" {
		viper.SetConfigType("json")
		if err := viper.ReadConfig(strings.NewReader(contents)); err != nil {
			log.Errorf("cannot parse the ENV_CONTENTS configuration (JSON): %v", err)
			panic(err)
		}
	} else if err := viper.ReadInConfig(); err != nil {
		log.Errorf("cannot read env.toml from the working directory: %v", err)
		panic(err)
	}

	if err := viper.Unmarshal(&EnvConfig); err != nil {
		log.Errorf("cannot decode the configuration: %v", err)
		panic(err)
	}
	applyLogLevelEnv(&EnvConfig.Basic)
	// From here on the logger uses the configured level and format.
	log.Configure(EnvConfig.Basic.Env, EnvConfig.Basic.LogLevel, EnvConfig.Basic.LogFormat)
	return EnvConfig
}

// logLevelEnv is the environment variable that overrides Basic.LogLevel; every service of the stack accepts it.
const logLevelEnv = "LOG_LEVEL"

// applyLogLevelEnv sets Basic.LogLevel from LOG_LEVEL when that variable is set and not blank.
func applyLogLevelEnv(b *Basic) {
	if v := strings.TrimSpace(os.Getenv(logLevelEnv)); v != "" {
		b.LogLevel = v
	}
}
