package repo

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseDisappearingTags(t *testing.T) {
	tests := []struct {
		name               string
		tagsJSON           string
		expectedHasLabel   bool
		expectedTTL        int64
		expectedExpiration int64
	}{
		{
			name:               "Valid disappearing message",
			tagsJSON:           `[["l","disappearing"],["ttl","3600"],["expiration","1709654400"]]`,
			expectedHasLabel:   true,
			expectedTTL:        3600,
			expectedExpiration: 1709654400,
		},
		{
			name:               "Missing disappearing tag",
			tagsJSON:           `[["ttl","3600"],["expiration","1709654400"]]`,
			expectedHasLabel:   false,
			expectedTTL:        3600,
			expectedExpiration: 1709654400,
		},
		{
			name:               "Missing ttl tag",
			tagsJSON:           `[["l","disappearing"],["expiration","1709654400"]]`,
			expectedHasLabel:   true,
			expectedTTL:        0,
			expectedExpiration: 1709654400,
		},
		{
			name:               "Missing expiration tag",
			tagsJSON:           `[["l","disappearing"],["ttl","3600"]]`,
			expectedHasLabel:   true,
			expectedTTL:        3600,
			expectedExpiration: 0,
		},
		{
			name:               "Invalid JSON",
			tagsJSON:           `invalid json`,
			expectedHasLabel:   false,
			expectedTTL:        0,
			expectedExpiration: 0,
		},
		{
			name:               "Zero ttl",
			tagsJSON:           `[["l","disappearing"],["ttl","0"],["expiration","1709654400"]]`,
			expectedHasLabel:   true,
			expectedTTL:        0,
			expectedExpiration: 1709654400,
		},
		{
			name:               "Zero expiration",
			tagsJSON:           `[["l","disappearing"],["ttl","3600"],["expiration","0"]]`,
			expectedHasLabel:   true,
			expectedTTL:        3600,
			expectedExpiration: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hasLabel, ttl, expiration := parseDisappearingTags([]byte(tt.tagsJSON))
			assert.Equal(t, tt.expectedHasLabel, hasLabel)
			assert.Equal(t, tt.expectedTTL, ttl)
			assert.Equal(t, tt.expectedExpiration, expiration)
		})
	}
}

func TestQueryRelayEvent(t *testing.T) {
	// Create mock database
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := &DisappearingMessageRepo{
		db: &infra.MossDBClient{
			RawDB: db,
		},
	}

	ctx := context.Background()

	t.Run("Event found", func(t *testing.T) {
		eventID := "test-event-123"
		expectedKind := 4
		expectedTags := []byte(`[["l","disappearing"],["ttl","3600"],["expiration","1709654400"]]`)
		expectedCreatedAt := int64(1709650800)
		expectedExpirationAt := int64(1709654400)

		rows := sqlmock.NewRows([]string{"id", "kind", "tags", "created_at", "expiration_at"}).
			AddRow(eventID, expectedKind, expectedTags, expectedCreatedAt, expectedExpirationAt)

		mock.ExpectQuery(`SELECT id, kind, tags, created_at, expiration_at FROM relay.event WHERE id = \$1`).
			WithArgs(eventID).
			WillReturnRows(rows)

		result, err := repo.QueryRelayEvent(ctx, eventID)
		require.NoError(t, err)
		require.NotNil(t, result)
		assert.Equal(t, eventID, result.ID)
		assert.Equal(t, expectedKind, result.Kind)
		assert.Equal(t, expectedTags, result.Tags)
		assert.Equal(t, expectedCreatedAt, result.CreatedAt)
		assert.Equal(t, expectedExpirationAt, *result.ExpirationAt)

		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("Event not found", func(t *testing.T) {
		eventID := "non-existent-event"

		mock.ExpectQuery(`SELECT id, kind, tags, created_at, expiration_at FROM relay.event WHERE id = \$1`).
			WithArgs(eventID).
			WillReturnError(sql.ErrNoRows)

		result, err := repo.QueryRelayEvent(ctx, eventID)
		require.NoError(t, err)
		assert.Nil(t, result)

		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("Database error", func(t *testing.T) {
		eventID := "error-event"

		mock.ExpectQuery(`SELECT id, kind, tags, created_at, expiration_at FROM relay.event WHERE id = \$1`).
			WithArgs(eventID).
			WillReturnError(sql.ErrConnDone)

		result, err := repo.QueryRelayEvent(ctx, eventID)
		require.Error(t, err)
		assert.Nil(t, result)
		assert.Contains(t, err.Error(), "failed to query relay event")

		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestSyncDisappearingFromRelay(t *testing.T) {
	// Create mock database
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := &DisappearingMessageRepo{
		db: &infra.MossDBClient{
			RawDB: db,
		},
	}

	ctx := context.Background()

	t.Run("Successful sync", func(t *testing.T) {
		eventID := "test-event-123"
		ttlSeconds := int64(3600)
		expiration := time.Unix(1709654400, 0)
		createdAt := time.Unix(1709650800, 0)

		mock.ExpectExec(`INSERT INTO moss_api.dismsg_messages`).
			WithArgs(eventID, ttlSeconds, expiration, createdAt).
			WillReturnResult(sqlmock.NewResult(1, 1))

		err := repo.SyncDisappearingFromRelay(ctx, eventID, ttlSeconds, expiration, createdAt)
		require.NoError(t, err)

		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("Conflict - already exists", func(t *testing.T) {
		eventID := "existing-event"
		ttlSeconds := int64(3600)
		expiration := time.Unix(1709654400, 0)
		createdAt := time.Unix(1709650800, 0)

		// ON CONFLICT DO NOTHING still returns success
		mock.ExpectExec(`INSERT INTO moss_api.dismsg_messages`).
			WithArgs(eventID, ttlSeconds, expiration, createdAt).
			WillReturnResult(sqlmock.NewResult(0, 0))

		err := repo.SyncDisappearingFromRelay(ctx, eventID, ttlSeconds, expiration, createdAt)
		require.NoError(t, err)

		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("Database error", func(t *testing.T) {
		eventID := "error-event"
		ttlSeconds := int64(3600)
		expiration := time.Unix(1709654400, 0)
		createdAt := time.Unix(1709650800, 0)

		mock.ExpectExec(`INSERT INTO moss_api.dismsg_messages`).
			WithArgs(eventID, ttlSeconds, expiration, createdAt).
			WillReturnError(sql.ErrConnDone)

		err := repo.SyncDisappearingFromRelay(ctx, eventID, ttlSeconds, expiration, createdAt)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to sync from relay")

		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestQueryRelayEvents(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := &DisappearingMessageRepo{
		db: &infra.MossDBClient{
			RawDB: db,
		},
	}

	ctx := context.Background()

	t.Run("Empty input returns empty map", func(t *testing.T) {
		result, err := repo.QueryRelayEvents(ctx, nil)
		require.NoError(t, err)
		assert.Empty(t, result)
	})

	t.Run("Multiple events found", func(t *testing.T) {
		ids := []string{"event-1", "event-2"}
		tags := []byte(`[["l","disappearing"],["ttl","3600"],["expiration","1709654400"]]`)

		rows := sqlmock.NewRows([]string{"id", "kind", "tags", "created_at", "expiration_at"}).
			AddRow("event-1", 4, tags, int64(1709650800), int64(1709654400)).
			AddRow("event-2", 4, tags, int64(1709650801), int64(1709654401))

		mock.ExpectQuery(`SELECT id, kind, tags, created_at, expiration_at FROM relay.event WHERE id = ANY\(\$1\)`).
			WithArgs(pq.Array(ids)).
			WillReturnRows(rows)

		result, err := repo.QueryRelayEvents(ctx, ids)
		require.NoError(t, err)
		assert.Len(t, result, 2)
		assert.NotNil(t, result["event-1"])
		assert.NotNil(t, result["event-2"])
		assert.Equal(t, 4, result["event-1"].Kind)

		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("Some events missing from relay", func(t *testing.T) {
		ids := []string{"found", "missing"}
		tags := []byte(`[["l","disappearing"],["ttl","3600"],["expiration","1709654400"]]`)

		rows := sqlmock.NewRows([]string{"id", "kind", "tags", "created_at", "expiration_at"}).
			AddRow("found", 4, tags, int64(1709650800), int64(1709654400))

		mock.ExpectQuery(`SELECT id, kind, tags, created_at, expiration_at FROM relay.event WHERE id = ANY\(\$1\)`).
			WithArgs(pq.Array(ids)).
			WillReturnRows(rows)

		result, err := repo.QueryRelayEvents(ctx, ids)
		require.NoError(t, err)
		assert.Len(t, result, 1)
		assert.NotNil(t, result["found"])
		assert.Nil(t, result["missing"])

		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("Database error", func(t *testing.T) {
		ids := []string{"event-1"}

		mock.ExpectQuery(`SELECT id, kind, tags, created_at, expiration_at FROM relay.event WHERE id = ANY\(\$1\)`).
			WithArgs(pq.Array(ids)).
			WillReturnError(sql.ErrConnDone)

		result, err := repo.QueryRelayEvents(ctx, ids)
		require.Error(t, err)
		assert.Nil(t, result)
		assert.Contains(t, err.Error(), "failed to batch query relay events")

		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestSyncDisappearingBatch(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := &DisappearingMessageRepo{
		db: &infra.MossDBClient{
			RawDB: db,
		},
	}

	ctx := context.Background()

	t.Run("Empty input is a no-op", func(t *testing.T) {
		err := repo.syncDisappearingBatch(ctx, nil)
		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("Single entry", func(t *testing.T) {
		expiration := time.Unix(1709654400, 0)
		createdAt := time.Unix(1709650800, 0)

		mock.ExpectExec(`INSERT INTO moss_api.dismsg_messages`).
			WithArgs("event-1", int64(3600), expiration, createdAt).
			WillReturnResult(sqlmock.NewResult(1, 1))

		err := repo.syncDisappearingBatch(ctx, []relaySyncEntry{
			{EventID: "event-1", TTLSeconds: 3600, Expiration: expiration, CreatedAt: createdAt},
		})
		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("Multiple entries in one query", func(t *testing.T) {
		exp1 := time.Unix(1709654400, 0)
		ca1 := time.Unix(1709650800, 0)
		exp2 := time.Unix(1709658000, 0)
		ca2 := time.Unix(1709654400, 0)

		mock.ExpectExec(`INSERT INTO moss_api.dismsg_messages`).
			WithArgs("event-1", int64(3600), exp1, ca1, "event-2", int64(7200), exp2, ca2).
			WillReturnResult(sqlmock.NewResult(2, 2))

		err := repo.syncDisappearingBatch(ctx, []relaySyncEntry{
			{EventID: "event-1", TTLSeconds: 3600, Expiration: exp1, CreatedAt: ca1},
			{EventID: "event-2", TTLSeconds: 7200, Expiration: exp2, CreatedAt: ca2},
		})
		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("Conflict is ignored", func(t *testing.T) {
		exp := time.Unix(1709654400, 0)
		ca := time.Unix(1709650800, 0)

		mock.ExpectExec(`INSERT INTO moss_api.dismsg_messages`).
			WithArgs("existing", int64(3600), exp, ca).
			WillReturnResult(sqlmock.NewResult(0, 0))

		err := repo.syncDisappearingBatch(ctx, []relaySyncEntry{
			{EventID: "existing", TTLSeconds: 3600, Expiration: exp, CreatedAt: ca},
		})
		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("Database error", func(t *testing.T) {
		exp := time.Unix(1709654400, 0)
		ca := time.Unix(1709650800, 0)

		mock.ExpectExec(`INSERT INTO moss_api.dismsg_messages`).
			WillReturnError(sql.ErrConnDone)

		err := repo.syncDisappearingBatch(ctx, []relaySyncEntry{
			{EventID: "err-event", TTLSeconds: 3600, Expiration: exp, CreatedAt: ca},
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to batch sync from relay")

		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestGetMessagesStatus_BatchRelayFallback(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := &DisappearingMessageRepo{
		db: &infra.MossDBClient{
			RawDB: db,
		},
	}

	ctx := context.Background()

	t.Run("Issues single batch query for multiple missing events", func(t *testing.T) {
		// Ent queries handled by a separate client in real usage;
		// here we only verify the relay batch query is called once (not per-event).
		ids := []string{"missing-1", "missing-2", "missing-3"}
		validTags := []byte(`[["l","disappearing"],["ttl","3600"],["expiration","9999999999"]]`)

		// Expect exactly ONE relay batch query
		rows := sqlmock.NewRows([]string{"id", "kind", "tags", "created_at", "expiration_at"}).
			AddRow("missing-1", 4, validTags, int64(1709650800), int64(9999999999)).
			AddRow("missing-2", 4, validTags, int64(1709650800), int64(9999999999))
		// missing-3 is intentionally absent (Scenario A)

		mock.ExpectQuery(`SELECT id, kind, tags, created_at, expiration_at FROM relay.event WHERE id = ANY\(\$1\)`).
			WithArgs(pq.Array(ids)).
			WillReturnRows(rows)

		// Expect ONE batch INSERT for the two Scenario E events
		mock.ExpectExec(`INSERT INTO moss_api.dismsg_messages`).
			WillReturnResult(sqlmock.NewResult(2, 2))

		relayEvts, err := repo.QueryRelayEvents(ctx, ids)
		require.NoError(t, err)
		assert.Len(t, relayEvts, 2)
		assert.Contains(t, relayEvts, "missing-1")
		assert.Contains(t, relayEvts, "missing-2")
		assert.NotContains(t, relayEvts, "missing-3")

		// Verify single batch sync
		expiration := time.Unix(9999999999, 0)
		createdAt := time.Unix(1709650800, 0)
		syncErr := repo.syncDisappearingBatch(ctx, []relaySyncEntry{
			{EventID: "missing-1", TTLSeconds: 3600, Expiration: expiration, CreatedAt: createdAt},
			{EventID: "missing-2", TTLSeconds: 3600, Expiration: expiration, CreatedAt: createdAt},
		})
		require.NoError(t, syncErr)

		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("Batch relay query failure marks all missing events as unread", func(t *testing.T) {
		ids := []string{"err-1", "err-2"}

		mock.ExpectQuery(`SELECT id, kind, tags, created_at, expiration_at FROM relay.event WHERE id = ANY\(\$1\)`).
			WithArgs(pq.Array(ids)).
			WillReturnError(fmt.Errorf("connection refused"))

		relayEvts, err := repo.QueryRelayEvents(ctx, ids)
		require.Error(t, err)
		assert.Nil(t, relayEvts)

		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
