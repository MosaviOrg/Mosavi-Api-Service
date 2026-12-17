package repo

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
)

// Kind0Row is a kind=0 event fetched from relay.event (created_at already normalized to unix seconds).
type Kind0Row struct {
	ID        string
	Pubkey    string
	CreatedAt int64
	Content   string
}

// ProfileRow is a row (after parsing) written into mosavi_user.user_profile.
type ProfileRow struct {
	Pubkey     string
	Name       string
	NameRomaji string // precomputed from name
	NameGroup  string // precomputed from name
	Avatar     string
	About      string
	Nip05      string
	Lud16      string
	Gender     string
	Location   string
	Deleted    *bool
	CreatedAt  int64
	RawContent string
	ParseOK    bool
	InsertedAt int64
}

// UserProfileBackfillRepo is the data access of the backfill:
//   - reads kind=0 from the relay event table of the main database (MossDBClient.RawDB, the schema is decided by Sql.RelayPath)
//   - writes mosavi_user.user_profile / profile_migration_state (MosaviUserDBClient.RawDB)
type UserProfileBackfillRepo struct {
	mossDB  *infra.MossDBClient       // reads the relay event table
	userDB  *infra.MosaviUserDBClient // writes mosavi_user
	schemas chatSchemas               // schema of the relay event table (Sql.RelayPath)

	userProfileTable    string
	migrationStateTable string

	createdAtIsUnixOK *bool
	createdAtTypeLock sync.Mutex
}

func NewUserProfileBackfillRepo(mossDB *infra.MossDBClient, userDB *infra.MosaviUserDBClient, cfg config.Env) *UserProfileBackfillRepo {
	schema := cfg.MosaviUserDB.Path
	if schema == "" {
		schema = "mosavi_user"
	}
	return &UserProfileBackfillRepo{
		mossDB:              mossDB,
		userDB:              userDB,
		userProfileTable:    fmt.Sprintf("%s.%s", schema, "user_profile"),
		migrationStateTable: fmt.Sprintf("%s.%s", schema, "profile_migration_state"),
		schemas:             newChatSchemas(cfg),
	}
}

// createdAtIsUnix probes whether relay.event.created_at is a unix integer column (cached).
// It reuses the same logic as daily_user_metric: int/numeric -> unix, otherwise treated as timestamp.
func (r *UserProfileBackfillRepo) createdAtIsUnix(ctx context.Context) (bool, error) {
	r.createdAtTypeLock.Lock()
	if r.createdAtIsUnixOK != nil {
		v := *r.createdAtIsUnixOK
		r.createdAtTypeLock.Unlock()
		return v, nil
	}
	r.createdAtTypeLock.Unlock()

	if r.mossDB == nil || r.mossDB.RawDB == nil {
		return false, fmt.Errorf("moss db client is not initialized")
	}

	var dataType string
	err := r.mossDB.RawDB.QueryRowContext(ctx, `
SELECT data_type
FROM information_schema.columns
WHERE table_schema = $1 AND table_name = 'event' AND column_name = 'created_at'`, r.schemas.relaySchema()).Scan(&dataType)
	if err != nil {
		return false, err
	}

	isUnix := strings.Contains(dataType, "int") || strings.Contains(dataType, "numeric")

	r.createdAtTypeLock.Lock()
	r.createdAtIsUnixOK = &isUnix
	r.createdAtTypeLock.Unlock()
	return isUnix, nil
}

// FetchKind0Batch fetches a batch of kind=0 events with keyset paging in ascending (created_at, id) order.
// lastCreatedAt/lastEventID are the checkpoint cursor (pass 0/"" to start from the beginning).
func (r *UserProfileBackfillRepo) FetchKind0Batch(ctx context.Context, lastCreatedAt int64, lastEventID string, limit int) ([]Kind0Row, error) {
	if r.mossDB == nil || r.mossDB.RawDB == nil {
		return nil, fmt.Errorf("moss db client is not initialized")
	}
	isUnix, err := r.createdAtIsUnix(ctx)
	if err != nil {
		return nil, err
	}

	var query string
	if isUnix {
		query = `
SELECT id, pubkey, created_at, content
FROM {relay_schema}.event
WHERE kind = 0
  AND (created_at > $1 OR (created_at = $1 AND id > $2))
ORDER BY created_at ASC, id ASC
LIMIT $3`
	} else {
		// timestamp column: use EXTRACT(EPOCH)::bigint to normalize to unix seconds for cursor comparison and return
		query = `
SELECT id, pubkey, EXTRACT(EPOCH FROM created_at)::bigint AS created_at, content
FROM {relay_schema}.event
WHERE kind = 0
  AND (EXTRACT(EPOCH FROM created_at)::bigint > $1
       OR (EXTRACT(EPOCH FROM created_at)::bigint = $1 AND id > $2))
ORDER BY EXTRACT(EPOCH FROM created_at)::bigint ASC, id ASC
LIMIT $3`
	}

	rows, err := r.mossDB.RawDB.QueryContext(ctx, r.schemas.sql(query), lastCreatedAt, lastEventID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Kind0Row, 0, limit)
	for rows.Next() {
		var row Kind0Row
		if err := rows.Scan(&row.ID, &row.Pubkey, &row.CreatedAt, &row.Content); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// BatchUpsert upserts in batch into mosavi_user.user_profile.
// Deduplicate by pubkey within the batch keeping the latest + WHERE EXCLUDED.created_at >= existing -> keep the latest per pubkey.
func (r *UserProfileBackfillRepo) BatchUpsert(ctx context.Context, rows []ProfileRow) (int64, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	if r.userDB == nil || r.userDB.RawDB == nil {
		return 0, fmt.Errorf("mosavi_user db client is not initialized")
	}

	query, args := buildBatchUpsertQuery(r.userProfileTable, rows)
	res, err := r.userDB.RawDB.ExecContext(ctx, query, args...)
	if err != nil {
		log.Debugf("[UserProfileBackfillRepo] batch upsert failed: %v", err)
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// dedupeLatestByPubkey deduplicates by pubkey within the batch, keeping only the one with the largest (latest) created_at per pubkey.
// relay.event has several historical kind=0 events for the same pubkey; when they land in the same batch, a single
// INSERT ... ON CONFLICT (pubkey) would contain duplicate conflict keys, and PG reports "cannot affect row a second time".
// WHERE EXCLUDED.created_at >= existing only handles "incoming vs already in the table" and cannot handle "duplicates within the same batch", so deduplicate here.
// Keep first-appearance order (stable SQL, easy to unit test); when created_at is equal the later one wins (consistent with the >= guard and
// "take the larger id for the same created_at" under an ascending (created_at,id) scan).
func dedupeLatestByPubkey(rows []ProfileRow) []ProfileRow {
	if len(rows) <= 1 {
		return rows
	}
	pos := make(map[string]int, len(rows)) // pubkey -> index in out
	out := make([]ProfileRow, 0, len(rows))
	for _, row := range rows {
		if i, ok := pos[row.Pubkey]; ok {
			if row.CreatedAt >= out[i].CreatedAt {
				out[i] = row
			}
			continue
		}
		pos[row.Pubkey] = len(out)
		out = append(out, row)
	}
	return out
}

// buildBatchUpsertQuery builds the batch upsert SQL and its arguments (a pure function, easy to unit test).
// 15 columns per row, including the name_romaji/name_group precomputed from name; the ON CONFLICT guard
// EXCLUDED.created_at >= existing, together with processing in ascending created_at, keeps the latest per pubkey.
// The entry point first deduplicates by pubkey, preventing duplicate conflict keys in the same batch from failing the whole batch.
func buildBatchUpsertQuery(table string, rows []ProfileRow) (string, []any) {
	rows = dedupeLatestByPubkey(rows)
	const cols = 15
	valueStrings := make([]string, 0, len(rows))
	args := make([]any, 0, len(rows)*cols)
	for i, row := range rows {
		base := i * cols
		ph := make([]string, cols)
		for j := 0; j < cols; j++ {
			ph[j] = fmt.Sprintf("$%d", base+j+1)
		}
		valueStrings = append(valueStrings, "("+strings.Join(ph, ",")+")")

		var deleted any
		if row.Deleted != nil {
			deleted = *row.Deleted
		}
		args = append(args,
			row.Pubkey, row.Name, row.NameRomaji, row.NameGroup, row.Avatar, row.About, row.Nip05, row.Lud16,
			row.Gender, row.Location, deleted, row.CreatedAt, row.RawContent,
			row.ParseOK, row.InsertedAt,
		)
	}

	return fmt.Sprintf(`INSERT INTO %s
  (pubkey, name, name_romaji, name_group, avatar, about, nip05, lud16, gender, location, deleted, created_at, raw_content, parse_ok, inserted_at)
VALUES %s
ON CONFLICT (pubkey) DO UPDATE SET
  name=EXCLUDED.name, name_romaji=EXCLUDED.name_romaji, name_group=EXCLUDED.name_group,
  avatar=EXCLUDED.avatar, about=EXCLUDED.about,
  nip05=EXCLUDED.nip05, lud16=EXCLUDED.lud16, gender=EXCLUDED.gender,
  location=EXCLUDED.location, deleted=EXCLUDED.deleted,
  created_at=EXCLUDED.created_at, raw_content=EXCLUDED.raw_content,
  parse_ok=EXCLUDED.parse_ok, inserted_at=EXCLUDED.inserted_at
WHERE EXCLUDED.created_at >= %s.created_at`,
		table, strings.Join(valueStrings, ","), table), args
}

// LoadCursor reads the checkpoint (single row id=1). With no record it returns 0/""/0.
func (r *UserProfileBackfillRepo) LoadCursor(ctx context.Context) (lastCreatedAt int64, lastEventID string, processed int64, err error) {
	if r.userDB == nil || r.userDB.RawDB == nil {
		return 0, "", 0, fmt.Errorf("mosavi_user db client is not initialized")
	}
	q := fmt.Sprintf(`SELECT last_created_at, last_event_id, processed_count FROM %s WHERE id = 1`, r.migrationStateTable)
	var eid sql.NullString
	row := r.userDB.RawDB.QueryRowContext(ctx, q)
	if err := row.Scan(&lastCreatedAt, &eid, &processed); err != nil {
		if err == sql.ErrNoRows {
			return 0, "", 0, nil
		}
		return 0, "", 0, err
	}
	return lastCreatedAt, eid.String, processed, nil
}

// SaveCursor upserts the checkpoint (single row id=1).
func (r *UserProfileBackfillRepo) SaveCursor(ctx context.Context, lastCreatedAt int64, lastEventID string, processed int64) error {
	if r.userDB == nil || r.userDB.RawDB == nil {
		return fmt.Errorf("mosavi_user db client is not initialized")
	}
	q := fmt.Sprintf(`INSERT INTO %s (id, last_event_id, last_created_at, processed_count, updated_at)
VALUES (1, $1, $2, $3, EXTRACT(EPOCH FROM now())::bigint)
ON CONFLICT (id) DO UPDATE SET
  last_event_id=EXCLUDED.last_event_id,
  last_created_at=EXCLUDED.last_created_at,
  processed_count=EXCLUDED.processed_count,
  updated_at=EXCLUDED.updated_at`, r.migrationStateTable)
	_, err := r.userDB.RawDB.ExecContext(ctx, q, lastEventID, lastCreatedAt, processed)
	return err
}

// ResetCursor clears the checkpoint (backfill from the beginning).
func (r *UserProfileBackfillRepo) ResetCursor(ctx context.Context) error {
	if r.userDB == nil || r.userDB.RawDB == nil {
		return fmt.Errorf("mosavi_user db client is not initialized")
	}
	q := fmt.Sprintf(`DELETE FROM %s WHERE id = 1`, r.migrationStateTable)
	_, err := r.userDB.RawDB.ExecContext(ctx, q)
	return err
}
