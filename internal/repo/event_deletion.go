package repo

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/lib/pq"
)

// EventDeletionRepo is the data access layer of clearing messages along with a block.
// It reads the relay event table across schemas: fetches the event ids of the kind=4001 channel messages recently published by the blocked users in the channel.
// It does not delete from the relay event table directly - deletion is delegated to the Relay by publishing a kind5 from the server (NIP-09 model).
// The relay schema name is decided by Sql.RelayPath (default relay).
type EventDeletionRepo struct {
	db      *infra.MossDBClient
	schemas chatSchemas
}

func NewEventDeletionRepo(db *infra.MossDBClient, config config.Env) *EventDeletionRepo {
	return &EventDeletionRepo{db: db, schemas: newChatSchemas(config)}
}

// queryDeletableEventIDs queries the set of event ids of the channel messages (kind=4001) that authors (the blocked users) published in channel channelID with created_at >= sinceSec,
// ordered by id ascending (so that Relay deduplication is stable and resending is idempotent).
//
// Grey-text system notices are also kind=4001, but their author is always the service pubkey, so the filter pubkey = ANY(authors)
// excludes them naturally. tagvalues && ARRAY[channelID] reuses the partial GIN index of relay.event (kind=4001).
const queryDeletableEventIDs = `
SELECT COALESCE(json_agg(e.id ORDER BY e.id ASC), '[]'::json)
FROM {relay_schema}.event e
WHERE e.kind = 4001
  AND e.pubkey = ANY($1)
  AND e.tagvalues && ARRAY[$2]
  AND e.created_at >= $3`

// QueryDeletableEventIDs returns the list of event ids to delete (an empty slice when there is no match).
func (r *EventDeletionRepo) QueryDeletableEventIDs(ctx context.Context, channelID string, authors []string, sinceSec int64) ([]string, error) {
	var data []byte
	err := r.db.RawDB.QueryRowContext(ctx, r.schemas.sql(queryDeletableEventIDs), pq.Array(authors), channelID, sinceSec).Scan(&data)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0)
	if len(data) > 0 {
		if err := json.Unmarshal(data, &ids); err != nil {
			return nil, err
		}
	}
	return ids, nil
}

// BeginTx starts a database transaction. For "database delete + kind5 atomicity": the delete runs inside the transaction and its commit is gated by the success of the kind5 publish.
func (r *EventDeletionRepo) BeginTx(ctx context.Context) (*sql.Tx, error) {
	return r.db.RawDB.BeginTx(ctx, nil)
}

// DeleteEventsByIDsTx deletes the events with the given ids from relay.event inside the given transaction (step 3 of the event deletion) and returns the number of rows actually deleted.
// Cross-schema write: this service's database user needs DELETE permission on relay.event.
func (r *EventDeletionRepo) DeleteEventsByIDsTx(ctx context.Context, tx *sql.Tx, ids []string) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	res, err := tx.ExecContext(ctx, r.schemas.sql(`DELETE FROM {relay_schema}.event WHERE id = ANY($1)`), pq.Array(ids))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
