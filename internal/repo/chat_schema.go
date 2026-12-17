package repo

import (
	"strings"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
)

// Schema placeholders in the raw SQL of channel messages.
// channel_members / channels are in the schema of the channel service, and event and extract_p_tag_value are in the schema of relay;
// neither is in this connection's search_path, so the SQL must qualify them; the names differ per deployment and are decided by the configuration.
const (
	channelSchemaPlaceholder = "{channel_schema}"
	relaySchemaPlaceholder   = "{relay_schema}"

	// The fallback values are the hard-coded values from before the change, so behaviour is the same as before when not configured.
	defaultChannelSchema = "mosavi_channel"
	defaultRelaySchema   = "relay"
)

type chatSchemas struct {
	channel string
	relay   string
}

func newChatSchemas(config config.Env) chatSchemas {
	return chatSchemas{channel: config.Sql.ChannelPath, relay: config.Sql.RelayPath}
}

// sql replaces the placeholders with the actual schemas.
//
// The fallback lives on the read side rather than in the constructor: some tests construct the repo directly with zero values,
// and with zero values the generated SQL is the same as before the change.
func (s chatSchemas) sql(query string) string {
	return strings.NewReplacer(
		channelSchemaPlaceholder, s.channelSchema(),
		relaySchemaPlaceholder, s.relaySchema(),
	).Replace(query)
}

// channelSchema / relaySchema return the actual schema names (falling back to the hard-coded values from before the change when not configured).
// Besides placeholder replacement, they are also used as the table_schema parameter of information_schema queries.
func (s chatSchemas) channelSchema() string {
	if s.channel == "" {
		return defaultChannelSchema
	}
	return s.channel
}

func (s chatSchemas) relaySchema() string {
	if s.relay == "" {
		return defaultRelaySchema
	}
	return s.relay
}
