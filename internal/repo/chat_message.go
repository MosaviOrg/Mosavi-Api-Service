package repo

import (
	"context"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
)

// ChatMessageRepo is the data access layer of channel message sync / history query.
// It reads channel_members of the channel service (members / join time) and event of relay (kind=4001 events) across schemas, all raw SQL; schema names come from the configuration (see chat_schema.go).
// Queries return the event array JSON of json_agg (nil when there are no events), which the service parses into []res.ChatInboxEvent.
type ChatMessageRepo struct {
	db      *infra.MossDBClient
	schemas chatSchemas
}

func NewChatMessageRepo(db *infra.MossDBClient, config config.Env) *ChatMessageRepo {
	return &ChatMessageRepo{db: db, schemas: newChatSchemas(config)}
}

// QueryEventsSince endpoint 1, message sync: kind=4001 events of all channels the user is in and that are not disbanded (channels.deleted_at IS NULL),
// created_at >= GREATEST(sinceSec, joined_epoch), ordered by created_at ASC, id ASC, LIMIT limit (the service passes 501 to probe hasMore).
func (r *ChatMessageRepo) QueryEventsSince(ctx context.Context, pubkey string, sinceSec int64, limit int) ([]byte, error) {
	query := `
WITH mc AS (
  SELECT m.channel_id, EXTRACT(EPOCH FROM m.joined_at)::bigint AS joined_epoch
  FROM {channel_schema}.channel_members m
  JOIN {channel_schema}.channels c ON c.id = m.channel_id
  WHERE m.pubkey = $1 AND m.left_at IS NULL AND c.deleted_at IS NULL
)
SELECT json_agg(row_to_json(sub.*) ORDER BY sub.created_at ASC, sub.id ASC)
FROM (
  SELECT e.id, e.pubkey, e.created_at, e.kind, e.tags, e.content, e.sig
  FROM mc
  JOIN {relay_schema}.event e
    ON  e.kind = 4001
    AND {relay_schema}.extract_p_tag_value(e.tags) = mc.channel_id
    AND e.created_at >= GREATEST($2, mc.joined_epoch)
  ORDER BY e.created_at ASC, e.id ASC
  LIMIT $3
) sub`

	var data []byte
	err := r.db.RawDB.QueryRowContext(ctx, r.schemas.sql(query), pubkey, sinceSec, limit).Scan(&data)
	return data, err
}

// SQL: endpoint 2, single-channel history. after takes events after since (ascending); before takes events before since (descending inside, ascending output outside).
// Both add created_at >= joined_epoch to guard against history before joining; a non-member or disbanded channel (mc empty) naturally returns empty.
const (
	queryChannelMessagesAfter = `
WITH mc AS (
  SELECT m.channel_id, EXTRACT(EPOCH FROM m.joined_at)::bigint AS joined_epoch
  FROM {channel_schema}.channel_members m
  JOIN {channel_schema}.channels c ON c.id = m.channel_id
  WHERE m.pubkey = $1 AND m.left_at IS NULL AND m.channel_id = $2 AND c.deleted_at IS NULL
)
SELECT json_agg(row_to_json(sub.*) ORDER BY sub.created_at ASC, sub.id ASC)
FROM (
  SELECT e.id, e.pubkey, e.created_at, e.kind, e.tags, e.content, e.sig
  FROM mc
  JOIN {relay_schema}.event e
    ON  e.kind = 4001
    AND {relay_schema}.extract_p_tag_value(e.tags) = mc.channel_id
    AND e.created_at >= $3
    AND e.created_at >= mc.joined_epoch
  ORDER BY e.created_at ASC, e.id ASC
  LIMIT $4
) sub`

	queryChannelMessagesBefore = `
WITH mc AS (
  SELECT m.channel_id, EXTRACT(EPOCH FROM m.joined_at)::bigint AS joined_epoch
  FROM {channel_schema}.channel_members m
  JOIN {channel_schema}.channels c ON c.id = m.channel_id
  WHERE m.pubkey = $1 AND m.left_at IS NULL AND m.channel_id = $2 AND c.deleted_at IS NULL
)
SELECT json_agg(row_to_json(sub.*) ORDER BY sub.created_at ASC, sub.id ASC)
FROM (
  SELECT e.id, e.pubkey, e.created_at, e.kind, e.tags, e.content, e.sig
  FROM mc
  JOIN {relay_schema}.event e
    ON  e.kind = 4001
    AND {relay_schema}.extract_p_tag_value(e.tags) = mc.channel_id
    AND e.created_at <= $3
    AND e.created_at >= mc.joined_epoch
  ORDER BY e.created_at DESC, e.id DESC
  LIMIT $4
) sub`
)

// QueryChannelMessages endpoint 2, chat history: given channel, since/direction/pageSize. before=true takes events before since.
func (r *ChatMessageRepo) QueryChannelMessages(ctx context.Context, pubkey, chatID string, sinceSec int64, before bool, pageSize int) ([]byte, error) {
	query := queryChannelMessagesAfter
	if before {
		query = queryChannelMessagesBefore
	}
	var data []byte
	err := r.db.RawDB.QueryRowContext(ctx, r.schemas.sql(query), pubkey, chatID, sinceSec, pageSize).Scan(&data)
	return data, err
}
