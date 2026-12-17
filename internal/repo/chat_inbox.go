package repo

import (
	"context"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/lib/pq"
)

// ChatInboxRow single-channel result row of the aggregate query
type ChatInboxRow struct {
	ChatID      string
	UnreadCount int
	// EventListJSON result of json_agg (an array of event objects), nil when there are no events
	EventListJSON []byte
}

// ChatInboxRepo is the data access layer of the aggregated channel message pull.
// It reads channel_members of the channel service (membership check) and event of relay (message aggregation) across schemas; schema names come from the configuration (see chat_schema.go),
// neither table is under this service's ent schema, so everything goes through raw SQL.
type ChatInboxRepo struct {
	db      *infra.MossDBClient
	schemas chatSchemas
}

func NewChatInboxRepo(db *infra.MossDBClient, config config.Env) *ChatInboxRepo {
	return &ChatInboxRepo{db: db, schemas: newChatSchemas(config)}
}

// JoinedChannel a single channel of the full enumeration: chat_id + join time (epoch seconds).
type JoinedChannel struct {
	ChatID      string
	JoinedEpoch int64
}

// QueryAllJoinedChannels full enumeration: returns "all" channels that pubkey is currently in (left_at IS NULL) and that are not disbanded
// (channels.deleted_at IS NULL), together with joined_epoch,
// ordered by updated_at DESC (recently active first) with channel_id as the tie-breaker.
// Used for the full-enumeration mode when channels is empty on the first request (the client does not upload a list and the server enumerates by itself).
func (r *ChatInboxRepo) QueryAllJoinedChannels(ctx context.Context, pubkey string) ([]JoinedChannel, error) {
	query := `
SELECT m.channel_id, EXTRACT(EPOCH FROM m.joined_at)::bigint AS joined_epoch
FROM {channel_schema}.channel_members m
JOIN {channel_schema}.channels c ON c.id = m.channel_id
WHERE m.pubkey = $1
  AND m.left_at IS NULL
  AND c.deleted_at IS NULL
ORDER BY m.updated_at DESC, m.channel_id`

	rows, err := r.db.RawDB.QueryContext(ctx, r.schemas.sql(query), pubkey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]JoinedChannel, 0, 64)
	for rows.Next() {
		var jc JoinedChannel
		if err := rows.Scan(&jc.ChatID, &jc.JoinedEpoch); err != nil {
			return nil, err
		}
		result = append(result, jc)
	}
	return result, rows.Err()
}

// QueryMemberChannels membership check: returns the channels that pubkey is currently in (left_at IS NULL) and that are not disbanded
// (channels.deleted_at IS NULL) together with each join time (epoch seconds, used to clamp against history before joining).
// Requested channels not in the returned map are non-members or disbanded, and are silently dropped by the service layer.
func (r *ChatInboxRepo) QueryMemberChannels(ctx context.Context, pubkey string, chatIDs []string) (map[string]int64, error) {
	query := `
SELECT m.channel_id, EXTRACT(EPOCH FROM m.joined_at)::bigint AS joined_epoch
FROM {channel_schema}.channel_members m
JOIN {channel_schema}.channels c ON c.id = m.channel_id
WHERE m.pubkey = $1
  AND m.channel_id = ANY($2)
  AND m.left_at IS NULL
  AND c.deleted_at IS NULL`

	rows, err := r.db.RawDB.QueryContext(ctx, r.schemas.sql(query), pubkey, pq.Array(chatIDs))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string]int64, len(chatIDs))
	for rows.Next() {
		var chatID string
		var joinedEpoch int64
		if err := rows.Scan(&chatID, &joinedEpoch); err != nil {
			return nil, err
		}
		result[chatID] = joinedEpoch
	}
	return result, rows.Err()
}

// FilterNonEmptyChannels returns the chat_id of "non-empty" channels (keeping the input order).
// The non-empty criteria are exactly the same as the two criteria of QueryInbox, only short-circuiting with EXISTS and doing no counting / aggregation, so the cost is far lower than QueryInbox:
//   - has unread: an event exists (all msg_type, excluding the user's own, created_at > lastReadAt and >= joined_epoch)
//   - or has events: an event exists (all msg_type, including the user's own, created_at >= GREATEST(sinceSec, joined_epoch))
//
// Used on the first request to drop empty channels before paging, so that non-empty channels on later pages move up.
func (r *ChatInboxRepo) FilterNonEmptyChannels(ctx context.Context, myPubkey string, chatIDs []string, lastReadAts, joinedEpochs []int64, sinceSec int64) ([]string, error) {
	query := `
WITH req AS (
  SELECT u.chat_id, u.last_read_at, u.joined_epoch, u.ord
  FROM unnest($1::text[], $2::bigint[], $3::bigint[])
       WITH ORDINALITY AS u(chat_id, last_read_at, joined_epoch, ord)
)
SELECT r.chat_id
FROM req r
WHERE EXISTS (
    SELECT 1 FROM {relay_schema}.event
    WHERE kind = 4001
      AND {relay_schema}.extract_p_tag_value(tags) = r.chat_id
      AND created_at >  r.last_read_at
      AND created_at >= r.joined_epoch
      AND pubkey <> $4
  )
  OR EXISTS (
    SELECT 1 FROM {relay_schema}.event
    WHERE kind = 4001
      AND {relay_schema}.extract_p_tag_value(tags) = r.chat_id
      AND created_at >= GREATEST($5, r.joined_epoch)
  )
ORDER BY r.ord`

	rows, err := r.db.RawDB.QueryContext(ctx, r.schemas.sql(query),
		pq.Array(chatIDs), pq.Array(lastReadAts), pq.Array(joinedEpochs), myPubkey, sinceSec)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]string, 0, len(chatIDs))
	for rows.Next() {
		var chatID string
		if err := rows.Scan(&chatID); err != nil {
			return nil, err
		}
		result = append(result, chatID)
	}
	return result, rows.Err()
}

// QueryInbox aggregates the unread count and the latest events per channel.
// Arrays correspond one to one by index (all are channels that passed the membership check, keeping the input order):
//   - unread_count: all msg_type, excluding the user's own (pubkey<>myPubkey), open interval created_at > lastReadAt, a real count with no upper limit
//   - event_list: all msg_type, including the user's own, closed interval created_at >= GREATEST(sinceSec, joined_epoch), created_at desc, capped at 100 per channel
//
// Both queries add created_at >= joined_epoch to guard against history before joining;
// channel filtering uses scalar equality on the p-tag (relay.extract_p_tag_value(tags) = chat_id, reusing the existing IMMUTABLE function of the relay database),
// relying on the partial btree index event_kind4001_ptag_created_idx (relay.extract_p_tag_value(tags), created_at DESC) WHERE kind=4001,
// Single-channel range scan + TOP-N + count all rely on index ordering (replacing the old tagvalues partial GIN).
func (r *ChatInboxRepo) QueryInbox(ctx context.Context, myPubkey string, chatIDs []string, lastReadAts, joinedEpochs []int64, sinceSec int64) ([]ChatInboxRow, error) {
	query := `
WITH req AS (
  SELECT u.chat_id, u.last_read_at, u.joined_epoch, u.ord
  FROM unnest($1::text[], $2::bigint[], $3::bigint[])
       WITH ORDINALITY AS u(chat_id, last_read_at, joined_epoch, ord)
)
SELECT
  r.chat_id,
  cnt.unread_count,
  evs.event_list
FROM req r
CROSS JOIN LATERAL (
  SELECT count(*) AS unread_count
  FROM {relay_schema}.event
  WHERE kind = 4001
    AND {relay_schema}.extract_p_tag_value(tags) = r.chat_id
    AND created_at >  r.last_read_at
    AND created_at >= r.joined_epoch
    AND pubkey <> $4
) cnt
CROSS JOIN LATERAL (
  SELECT json_agg(row_to_json(e.*) ORDER BY e.created_at DESC) AS event_list
  FROM (
    SELECT id, pubkey, created_at, kind, tags, content, sig
    FROM {relay_schema}.event
    WHERE kind = 4001
      AND {relay_schema}.extract_p_tag_value(tags) = r.chat_id
      AND created_at >= GREATEST($5, r.joined_epoch)
    ORDER BY created_at DESC
    LIMIT 100
  ) e
) evs
ORDER BY r.ord`

	rows, err := r.db.RawDB.QueryContext(ctx, r.schemas.sql(query),
		pq.Array(chatIDs), pq.Array(lastReadAts), pq.Array(joinedEpochs), myPubkey, sinceSec)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]ChatInboxRow, 0, len(chatIDs))
	for rows.Next() {
		var row ChatInboxRow
		if err := rows.Scan(&row.ChatID, &row.UnreadCount, &row.EventListJSON); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, rows.Err()
}
