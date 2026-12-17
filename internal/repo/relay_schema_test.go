package repo

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func otherRelayConfig() config.Env {
	var cfg config.Env
	cfg.Sql.RelayPath = "other_relay"
	return cfg
}

// When Sql.RelayPath is not configured it falls back to relay, the same as the hard-coded value from before the change (mosavi behaviour unchanged).
func TestRelaySchemaDefault(t *testing.T) {
	assert.Equal(t, "relay", chatSchemas{}.relaySchema())
	assert.Equal(t, "relay", newChatSchemas(config.Env{}).relaySchema())
	assert.Equal(t, "other_relay", newChatSchemas(otherRelayConfig()).relaySchema())

	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	repo := NewEventDeletionRepo(&infra.MossDBClient{RawDB: db}, config.Env{})

	mock.ExpectQuery(`FROM relay\.event e\s+WHERE e\.kind = 4001`).
		WillReturnRows(sqlmock.NewRows([]string{"ids"}).AddRow([]byte(`[]`)))
	_, err = repo.QueryDeletableEventIDs(context.Background(), "ch", []string{"pk"}, 0)
	require.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// Clearing messages along with a block: both the query and the delete point at the configured relay schema (other_relay in this test).
func TestEventDeletionRelaySchemaFromConfig(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	repo := NewEventDeletionRepo(&infra.MossDBClient{RawDB: db}, otherRelayConfig())
	ctx := context.Background()

	mock.ExpectQuery(`FROM other_relay\.event e\s+WHERE e\.kind = 4001`).
		WillReturnRows(sqlmock.NewRows([]string{"ids"}).AddRow([]byte(`["e1","e2"]`)))
	ids, err := repo.QueryDeletableEventIDs(ctx, "ch", []string{"pk"}, 0)
	require.NoError(t, err)
	assert.Equal(t, []string{"e1", "e2"}, ids)

	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM other_relay\.event WHERE id = ANY`).
		WillReturnResult(sqlmock.NewResult(0, 2))
	tx, err := repo.BeginTx(ctx)
	require.NoError(t, err)
	n, err := repo.DeleteEventsByIDsTx(ctx, tx, ids)
	require.NoError(t, err)
	assert.Equal(t, int64(2), n)

	assert.NoError(t, mock.ExpectationsWereMet())
}

// DAU first-seen statistics: the created_at type probe and the event reads both point at the configured relay schema.
func TestDailyUserMetricRelaySchemaFromConfig(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	repo := NewDailyUserMetricRepo(&infra.MossDBClient{RawDB: db}, otherRelayConfig())

	mock.ExpectQuery(`FROM information_schema\.columns\s+WHERE table_schema = \$1`).
		WithArgs("other_relay").
		WillReturnRows(sqlmock.NewRows([]string{"data_type"}).AddRow("bigint"))
	mock.ExpectQuery(`FROM other_relay\.event\s+WHERE kind = 0`).
		WillReturnRows(sqlmock.NewRows([]string{"pubkey"}))

	start := time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC)
	_, err = repo.InsertUserFirstSeenFromEvents(apicontext.New(), start, start.Add(time.Hour))
	require.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// Profile backfill: the created_at type probe and the kind=0 reads both point at the configured relay schema.
func TestUserProfileBackfillRelaySchemaFromConfig(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	repo := NewUserProfileBackfillRepo(&infra.MossDBClient{RawDB: db}, nil, otherRelayConfig())

	mock.ExpectQuery(`FROM information_schema\.columns\s+WHERE table_schema = \$1`).
		WithArgs("other_relay").
		WillReturnRows(sqlmock.NewRows([]string{"data_type"}).AddRow("bigint"))
	mock.ExpectQuery(`FROM other_relay\.event\s+WHERE kind = 0`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "pubkey", "created_at", "content"}))

	_, err = repo.FetchKind0Batch(context.Background(), 0, "", 10)
	require.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}
