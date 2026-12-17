package repo

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	lockSQL   = `SELECT pg_try_advisory_lock\(\$1\)`
	unlockSQL = `SELECT pg_advisory_unlock\(\$1\)`
	deleteSQL = `WITH old AS \(\s+SELECT id FROM gateway\.user_daily_identity_first_stats\s+WHERE left\(record_date, 10\) < \$1\s+ORDER BY id\s+LIMIT \$2\s+\)\s+DELETE FROM gateway\.user_daily_identity_first_stats t\s+USING old\s+WHERE t\.id = old\.id`
)

func newRetentionRepo(t *testing.T, cfg config.Env) (*GatewayStatsRetentionRepo, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	return NewGatewayStatsRetentionRepo(&infra.MossDBClient{RawDB: db}, cfg), mock
}

func retentionOpts(batch, max int) GatewayStatsPurgeOptions {
	return GatewayStatsPurgeOptions{Cutoff: "2026-07-20", BatchSize: batch, MaxBatches: max}
}

// Nothing is deleted while another instance holds the lock.
func TestGatewayStatsPurgeSkipsWhenLocked(t *testing.T) {
	r, mock := newRetentionRepo(t, config.Env{})
	mock.ExpectQuery(lockSQL).WithArgs(gatewayStatsRetentionLockKey).
		WillReturnRows(sqlmock.NewRows([]string{"ok"}).AddRow(false))

	res, err := r.PurgeBefore(context.Background(), retentionOpts(5, 10))
	require.NoError(t, err)
	assert.False(t, res.Locked)
	assert.Zero(t, res.Deleted)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// Deletes in batches until a batch is short, then unlocks.
func TestGatewayStatsPurgeBatchesUntilShort(t *testing.T) {
	r, mock := newRetentionRepo(t, config.Env{})
	mock.ExpectQuery(lockSQL).WithArgs(gatewayStatsRetentionLockKey).
		WillReturnRows(sqlmock.NewRows([]string{"ok"}).AddRow(true))
	mock.ExpectExec(deleteSQL).WithArgs("2026-07-20", 5).WillReturnResult(sqlmock.NewResult(0, 5))
	mock.ExpectExec(deleteSQL).WithArgs("2026-07-20", 5).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectExec(unlockSQL).WithArgs(gatewayStatsRetentionLockKey).WillReturnResult(sqlmock.NewResult(0, 1))

	res, err := r.PurgeBefore(context.Background(), retentionOpts(5, 10))
	require.NoError(t, err)
	assert.Equal(t, GatewayStatsPurgeResult{Deleted: 7, Batches: 2, Locked: true}, res)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// No expired rows: stops after deleting 0 rows.
func TestGatewayStatsPurgeNothingToDelete(t *testing.T) {
	r, mock := newRetentionRepo(t, config.Env{})
	mock.ExpectQuery(lockSQL).WillReturnRows(sqlmock.NewRows([]string{"ok"}).AddRow(true))
	mock.ExpectExec(deleteSQL).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(unlockSQL).WillReturnResult(sqlmock.NewResult(0, 1))

	res, err := r.PurgeBefore(context.Background(), retentionOpts(5, 10))
	require.NoError(t, err)
	assert.Equal(t, GatewayStatsPurgeResult{Deleted: 0, Batches: 1, Locked: true}, res)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// Stops at the batch limit with Truncated=true (the rest continues next run).
func TestGatewayStatsPurgeStopsAtMaxBatches(t *testing.T) {
	r, mock := newRetentionRepo(t, config.Env{})
	mock.ExpectQuery(lockSQL).WillReturnRows(sqlmock.NewRows([]string{"ok"}).AddRow(true))
	mock.ExpectExec(deleteSQL).WillReturnResult(sqlmock.NewResult(0, 5))
	mock.ExpectExec(deleteSQL).WillReturnResult(sqlmock.NewResult(0, 5))
	mock.ExpectExec(unlockSQL).WillReturnResult(sqlmock.NewResult(0, 1))

	res, err := r.PurgeBefore(context.Background(), retentionOpts(5, 2))
	require.NoError(t, err)
	assert.Equal(t, GatewayStatsPurgeResult{Deleted: 10, Batches: 2, Locked: true, Truncated: true}, res)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// A failed delete returns an error and still unlocks.
func TestGatewayStatsPurgeDeleteErrorStillUnlocks(t *testing.T) {
	r, mock := newRetentionRepo(t, config.Env{})
	mock.ExpectQuery(lockSQL).WillReturnRows(sqlmock.NewRows([]string{"ok"}).AddRow(true))
	mock.ExpectExec(deleteSQL).WillReturnResult(sqlmock.NewResult(0, 5))
	mock.ExpectExec(deleteSQL).WillReturnError(errors.New("boom"))
	mock.ExpectExec(unlockSQL).WillReturnResult(sqlmock.NewResult(0, 1))

	res, err := r.PurgeBefore(context.Background(), retentionOpts(5, 10))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "delete batch 2")
	assert.Equal(t, int64(5), res.Deleted)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// A failed unlock is returned as an error (the connection is discarded; closing it releases the session lock).
func TestGatewayStatsPurgeUnlockError(t *testing.T) {
	r, mock := newRetentionRepo(t, config.Env{})
	mock.ExpectQuery(lockSQL).WillReturnRows(sqlmock.NewRows([]string{"ok"}).AddRow(true))
	mock.ExpectExec(deleteSQL).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(unlockSQL).WillReturnError(errors.New("conn lost"))

	_, err := r.PurgeBefore(context.Background(), retentionOpts(5, 10))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "advisory unlock")
}

// Nothing is deleted when taking the lock fails.
func TestGatewayStatsPurgeLockError(t *testing.T) {
	r, mock := newRetentionRepo(t, config.Env{})
	mock.ExpectQuery(lockSQL).WillReturnError(errors.New("down"))

	_, err := r.PurgeBefore(context.Background(), retentionOpts(5, 10))
	require.Error(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// Invalid options do not touch the database.
func TestGatewayStatsPurgeInvalidOptions(t *testing.T) {
	r, mock := newRetentionRepo(t, config.Env{})
	for _, opt := range []GatewayStatsPurgeOptions{
		{BatchSize: 5, MaxBatches: 1},
		{Cutoff: "2026-07-20", MaxBatches: 1},
		{Cutoff: "2026-07-20", BatchSize: 5},
	} {
		_, err := r.PurgeBefore(context.Background(), opt)
		assert.Error(t, err)
	}
	assert.NoError(t, mock.ExpectationsWereMet())
	_, err := (&GatewayStatsRetentionRepo{}).PurgeBefore(context.Background(), retentionOpts(5, 1))
	assert.ErrorIs(t, err, errNoRetentionDB)
}

// With Sql.GatewayPath configured, the delete targets that schema.
func TestGatewayStatsPurgeUsesConfiguredSchema(t *testing.T) {
	var cfg config.Env
	cfg.Sql.GatewayPath = "custom_gateway"
	r, mock := newRetentionRepo(t, cfg)
	mock.ExpectQuery(lockSQL).WillReturnRows(sqlmock.NewRows([]string{"ok"}).AddRow(true))
	mock.ExpectExec(`FROM custom_gateway\.user_daily_identity_first_stats`).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(unlockSQL).WillReturnResult(sqlmock.NewResult(0, 1))

	_, err := r.PurgeBefore(context.Background(), retentionOpts(5, 1))
	require.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}
