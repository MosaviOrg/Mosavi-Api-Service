package repo

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
)

// gatewayStatsRetentionLockKey is the session-level advisory lock key of the retention cleanup (ASCII "GWSTRET1").
// When several api instances fire at the same time, only the one holding the lock deletes; the others skip.
const gatewayStatsRetentionLockKey int64 = 0x4757535452455431

// errNoRetentionDB means RawDB is not injected (only happens with a broken test setup).
var errNoRetentionDB = errors.New("gateway stats retention: raw db is not configured")

// GatewayStatsRetentionRepo deletes rows past the retention period from the gateway statistics table
// user_daily_identity_first_stats (schema Sql.GatewayPath).
type GatewayStatsRetentionRepo struct {
	db            *infra.MossDBClient
	gatewaySchema string
}

func NewGatewayStatsRetentionRepo(db *infra.MossDBClient, config config.Env) *GatewayStatsRetentionRepo {
	return &GatewayStatsRetentionRepo{db: db, gatewaySchema: config.Sql.GatewayPath}
}

// table returns the schema-qualified table name (gateway when Sql.GatewayPath is not configured, same as DailyUserMetricRepo).
func (repo *GatewayStatsRetentionRepo) table() string {
	schema := repo.gatewaySchema
	if schema == "" {
		schema = defaultGatewaySchema
	}
	return schema + ".user_daily_identity_first_stats"
}

// GatewayStatsPurgeOptions are the batch deletion options.
type GatewayStatsPurgeOptions struct {
	Cutoff     string        // delete rows with left(record_date, 10) < Cutoff, format YYYY-MM-DD (UTC+9, as record_date)
	BatchSize  int           // rows per batch
	MaxBatches int           // max batches per run (the rest is deleted on the next run)
	Pause      time.Duration // pause between batches to reduce impact on gateway writes
}

// GatewayStatsPurgeResult is the result of one run.
type GatewayStatsPurgeResult struct {
	Deleted   int64 // rows deleted
	Batches   int   // batches executed
	Locked    bool  // whether the lock was taken (false = another instance is running, skipped)
	Truncated bool  // stopped at the batch limit (rows remain)
}

// PurgeBefore deletes the rows whose date is earlier than Cutoff, in batches of BatchSize rows ordered by id:
// record_date is "YYYY-MM-DD UTC+9", so a row is deleted when left(record_date, 10) < Cutoff (a plain string
// comparison of the two dates).
//
// Concurrency: takes a session-level pg_try_advisory_lock on one pinned connection and returns immediately (Locked=false) if it is held elsewhere.
func (repo *GatewayStatsRetentionRepo) PurgeBefore(ctx context.Context, opt GatewayStatsPurgeOptions) (res GatewayStatsPurgeResult, err error) {
	if repo.db == nil || repo.db.RawDB == nil {
		return res, errNoRetentionDB
	}
	if opt.Cutoff == "" || opt.BatchSize <= 0 || opt.MaxBatches <= 0 {
		return res, fmt.Errorf("gateway stats retention: invalid options %+v", opt)
	}

	conn, err := repo.db.RawDB.Conn(ctx)
	if err != nil {
		return res, fmt.Errorf("get conn: %w", err)
	}
	defer conn.Close()

	if err = conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1)", gatewayStatsRetentionLockKey).Scan(&res.Locked); err != nil {
		return res, fmt.Errorf("advisory lock: %w", err)
	}
	if !res.Locked {
		return res, nil
	}
	defer func() {
		// unlock even when ctx is cancelled, with its own short timeout
		uctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, uErr := conn.ExecContext(uctx, "SELECT pg_advisory_unlock($1)", gatewayStatsRetentionLockKey); uErr != nil {
			// on unlock failure discard the connection (closing it releases the session lock) instead of returning it to the pool
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
			if err == nil {
				err = fmt.Errorf("advisory unlock: %w", uErr)
			}
		}
	}()

	query := fmt.Sprintf(`WITH old AS (
    SELECT id FROM %[1]s
    WHERE left(record_date, 10) < $1
    ORDER BY id
    LIMIT $2
)
DELETE FROM %[1]s t
USING old
WHERE t.id = old.id`, repo.table())

	for res.Batches < opt.MaxBatches {
		var r sql.Result
		r, err = conn.ExecContext(ctx, query, opt.Cutoff, opt.BatchSize)
		if err != nil {
			return res, fmt.Errorf("delete batch %d: %w", res.Batches+1, err)
		}
		res.Batches++
		n, raErr := r.RowsAffected()
		if raErr != nil {
			err = fmt.Errorf("rows affected: %w", raErr)
			return res, err
		}
		res.Deleted += n
		if n < int64(opt.BatchSize) {
			return res, nil
		}
		if opt.Pause > 0 {
			select {
			case <-ctx.Done():
				err = ctx.Err()
				return res, err
			case <-time.After(opt.Pause):
			}
		}
	}
	res.Truncated = true
	return res, nil
}
