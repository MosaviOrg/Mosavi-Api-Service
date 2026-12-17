package repo

import (
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// When Sql.GatewayPath is not configured it falls back to gateway, the same as the hard-coded value from before the change (mosavi behaviour unchanged).
func TestGatewayStatsTableDefault(t *testing.T) {
	assert.Equal(t, "gateway.user_daily_identity_first_stats", (&DailyUserMetricRepo{}).gatewayStatsTable())
	assert.Equal(t, "gateway.user_daily_identity_first_stats", NewDailyUserMetricRepo(nil, config.Env{}).gatewayStatsTable())
}

// After Sql.GatewayPath is configured, the three kinds of queries (DAU / regional split / range activity) all point at the configured schema.
func TestGatewayStatsTableFromConfig(t *testing.T) {
	var cfg config.Env
	cfg.Sql.GatewayPath = "other_gateway"

	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	repo := NewDailyUserMetricRepo(&infra.MossDBClient{RawDB: db}, cfg)
	ctx := apicontext.New()
	day := time.Date(2026, 9, 28, 0, 0, 0, 0, time.UTC)

	mock.ExpectQuery(`FROM other_gateway\.user_daily_identity_first_stats s WHERE s\.record_date IN`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
	n, err := repo.CountDAUIOS(ctx, day)
	require.NoError(t, err)
	assert.Equal(t, 3, n)

	mock.ExpectQuery(`FROM other_gateway\.user_daily_identity_first_stats s\s+WHERE s\.record_date IN`).
		WillReturnRows(sqlmock.NewRows([]string{"a", "b", "c", "d", "e"}).AddRow(1, 2, 3, 4, 5))
	_, err = repo.CountDAURegionSplit(ctx, day)
	require.NoError(t, err)

	mock.ExpectQuery(`FROM other_gateway\.user_daily_identity_first_stats s WHERE s\.type = 'launch'`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(7))
	n, err = repo.CountActiveUsersByDateRange(ctx, "2026-09-22", "2026-09-28", "")
	require.NoError(t, err)
	assert.Equal(t, 7, n)

	assert.NoError(t, mock.ExpectationsWereMet())
}
