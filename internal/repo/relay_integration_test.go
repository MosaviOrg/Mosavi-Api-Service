//go:build integration
// +build integration

package repo

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testPostgresDSN returns the DSN to use for integration tests.
// It reads TEST_POSTGRES_DSN from the environment; if unset the test is skipped.
func testPostgresDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN not set; skipping integration test")
	}
	return dsn
}

// TestRelayIntegration tests the connection to an actual relay database
// How to run: go test -tags=integration -v ./internal/repo -run TestRelayIntegration
func TestRelayIntegration(t *testing.T) {
	dsn := testPostgresDSN(t)
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err, "Failed to connect to relay database")
	defer db.Close()

	// Test the connection
	err = db.Ping()
	require.NoError(t, err, "Failed to ping relay database")

	repo := &DisappearingMessageRepo{
		db: &infra.MossDBClient{
			RawDB: db,
		},
	}

	ctx := context.Background()

	t.Run("Check relay.event table exists", func(t *testing.T) {
		var exists bool
		query := `SELECT EXISTS (
			SELECT FROM information_schema.tables
			WHERE table_schema = 'relay'
			AND table_name = 'event'
		)`
		err := db.QueryRowContext(ctx, query).Scan(&exists)
		require.NoError(t, err)
		assert.True(t, exists, "relay.event table should exist")
	})

	t.Run("Query relay.event structure", func(t *testing.T) {
		query := `SELECT column_name, data_type
				  FROM information_schema.columns
				  WHERE table_schema = 'relay'
				  AND table_name = 'event'
				  ORDER BY ordinal_position`

		rows, err := db.QueryContext(ctx, query)
		require.NoError(t, err)
		defer rows.Close()

		t.Log("\nrelay.event table structure:")
		for rows.Next() {
			var colName, dataType string
			err := rows.Scan(&colName, &dataType)
			require.NoError(t, err)
			t.Logf("  - %s: %s", colName, dataType)
		}
	})

	t.Run("Count events in relay.event", func(t *testing.T) {
		var count int
		err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM relay.event").Scan(&count)
		require.NoError(t, err)
		t.Logf("\nTotal events in relay.event: %d", count)
	})

	t.Run("Find disappearing messages in relay", func(t *testing.T) {
		query := `SELECT id, kind, tags, created_at, expiration_at
				  FROM relay.event
				  WHERE tags::text LIKE '%disappearing%'
				  LIMIT 5`

		rows, err := db.QueryContext(ctx, query)
		require.NoError(t, err)
		defer rows.Close()

		t.Log("\nSample disappearing messages:")
		count := 0
		for rows.Next() {
			var evt RelayEvent
			err := rows.Scan(&evt.ID, &evt.Kind, &evt.Tags, &evt.CreatedAt, &evt.ExpirationAt)
			require.NoError(t, err)

			isDisappearing, ttl, expiration := parseDisappearingTags(evt.Tags)
			t.Logf("\nEvent ID: %s", evt.ID)
			t.Logf("  Kind: %d", evt.Kind)
			t.Logf("  Created: %s", time.Unix(evt.CreatedAt, 0).Format(time.RFC3339))
			t.Logf("  Is Disappearing: %v", isDisappearing)
			if isDisappearing {
				t.Logf("  TTL: %d seconds", ttl)
				t.Logf("  Expiration: %s", time.Unix(expiration, 0).Format(time.RFC3339))
			}
			t.Logf("  Tags: %s", string(evt.Tags))
			count++
		}
		t.Logf("\nFound %d disappearing messages", count)
	})

	t.Run("Test QueryRelayEvent with real data", func(t *testing.T) {
		// First find a real event ID
		var eventID string
		err := db.QueryRowContext(ctx, "SELECT id FROM relay.event LIMIT 1").Scan(&eventID)
		if err == sql.ErrNoRows {
			t.Skip("No events in relay.event table")
			return
		}
		require.NoError(t, err)

		t.Logf("\nTesting QueryRelayEvent with ID: %s", eventID)

		// Query using the repo method
		result, err := repo.QueryRelayEvent(ctx, eventID)
		require.NoError(t, err)
		require.NotNil(t, result)

		t.Logf("Successfully queried event:")
		t.Logf("  ID: %s", result.ID)
		t.Logf("  Kind: %d", result.Kind)
		t.Logf("  Created: %s", time.Unix(result.CreatedAt, 0).Format(time.RFC3339))
	})

	t.Run("Test QueryRelayEvent with non-existent ID", func(t *testing.T) {
		result, err := repo.QueryRelayEvent(ctx, "non-existent-event-id-12345")
		require.NoError(t, err)
		assert.Nil(t, result, "Should return nil for non-existent event")
	})
}

func TestSyncDisappearingIntegration(t *testing.T) {
	dsn := testPostgresDSN(t)
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err, "Failed to connect to database")
	defer db.Close()

	err = db.Ping()
	require.NoError(t, err, "Failed to ping database")

	repo := &DisappearingMessageRepo{
		db: &infra.MossDBClient{
			RawDB: db,
		},
	}

	ctx := context.Background()

	t.Run("Check moss_api.dismsg_messages table exists", func(t *testing.T) {
		var exists bool
		query := `SELECT EXISTS (
			SELECT FROM information_schema.tables
			WHERE table_schema = 'moss_api'
			AND table_name = 'dismsg_messages'
		)`
		err := db.QueryRowContext(ctx, query).Scan(&exists)
		require.NoError(t, err)
		assert.True(t, exists, "moss_api.dismsg_messages table should exist")
	})

	t.Run("Sync a disappearing message from relay", func(t *testing.T) {
		// Find a real disappearing message
		query := `SELECT id, tags, created_at
				  FROM relay.event
				  WHERE tags::text LIKE '%disappearing%'
				  LIMIT 1`

		var eventID string
		var tags []byte
		var createdAt int64
		err := db.QueryRowContext(ctx, query).Scan(&eventID, &tags, &createdAt)
		if err == sql.ErrNoRows {
			t.Skip("No disappearing messages in relay")
			return
		}
		require.NoError(t, err)

		// Parse the tags
		isDisappearing, ttl, expirationTs := parseDisappearingTags(tags)
		require.True(t, isDisappearing, "Should be a disappearing message")

		t.Logf("\nSyncing event: %s", eventID)
		t.Logf("  TTL: %d seconds", ttl)
		t.Logf("  Expiration: %s", time.Unix(expirationTs, 0).Format(time.RFC3339))

		// Sync to dismsg_messages
		expiration := time.Unix(expirationTs, 0)
		created := time.Unix(createdAt, 0)
		err = repo.SyncDisappearingFromRelay(ctx, eventID, ttl, expiration, created)
		require.NoError(t, err, "Sync should succeed")

		// Verify that the insert succeeded
		var count int
		checkQuery := `SELECT COUNT(*) FROM moss_api.dismsg_messages WHERE event_id = $1`
		err = db.QueryRowContext(ctx, checkQuery, eventID).Scan(&count)
		require.NoError(t, err)
		assert.Equal(t, 1, count, "Event should be in dismsg_messages")

		t.Logf("✅ Successfully synced to moss_api.dismsg_messages")

		// Clean up the test data
		_, err = db.ExecContext(ctx, `DELETE FROM moss_api.dismsg_messages WHERE event_id = $1`, eventID)
		require.NoError(t, err)
		t.Logf("✅ Cleaned up test data")
	})
}
