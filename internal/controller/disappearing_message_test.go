package controller

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/service"
	"github.com/gin-gonic/gin"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testPubkey = "test-user-pubkey"

type testDB struct {
	*ent.Client
	dbPath string
	closer func()
}

func setupTestDB(t *testing.T) *testDB {
	testDir := "test"
	err := os.MkdirAll(testDir, 0755)
	require.NoError(t, err)

	dbPath := filepath.Join(testDir, "test.db")
	os.Remove(dbPath)

	// Open raw SQL connection first
	dsn := fmt.Sprintf("file:%s?cache=shared&_fk=1", dbPath)
	client, err := ent.Open(dialect.SQLite, dsn)
	require.NoError(t, err)

	err = client.Schema.Create(context.Background())
	require.NoError(t, err)

	closer := func() {
		client.Close()
	}

	return &testDB{
		Client: client,
		dbPath: dbPath,
		closer: closer,
	}
}

type mockServices struct {
	db      *testDB
	rawDB   *sql.DB
	repo    *repo.DisappearingMessageRepo
	service *service.DisappearingMessageService
}

func setupMockServices(t *testing.T) *mockServices {
	db := setupTestDB(t)

	// Open a separate raw SQL connection for RawDB using the same DSN as the Ent client
	rawDB, err := sql.Open("sqlite3", fmt.Sprintf("file:%s?cache=shared&_fk=1", db.dbPath))
	require.NoError(t, err)
	require.NoError(t, rawDB.PingContext(context.Background()))

	dbClient := &infra.MossDBClient{
		Client: db.Client,
		RawDB:  rawDB,
	}
	repo := repo.NewDisappearingMessageRepo(dbClient, config.Env{})
	svc := service.NewDisappearingMessageService(repo)

	return &mockServices{
		db:      db,
		rawDB:   rawDB,
		repo:    repo,
		service: svc,
	}
}

func setupTestEnv(t *testing.T) (*gin.Engine, *ent.Client, context.Context, func()) {
	ms := setupMockServices(t)

	controller := &DisappearingMessageController{
		Service: ms.service,
	}

	r := gin.New()
	v1 := r.Group("/api/v1")
	dismsg := v1.Group("/dismsg")
	{
		dismsg.POST("/status", controller.GetStatus)
		dismsg.POST("/open", controller.UpdateStatus)
	}

	ctx := context.Background()

	cleanup := func() {
		ms.rawDB.Close()
		ms.db.closer()
	}

	return r, ms.db.Client, ctx, cleanup
}

// Helper: get the message status
func getMessageStatus(t *testing.T, router *gin.Engine, eventID string) res.MessageStatusResult {
	reqBody := req.GetDisappearingMessageStatusRequest{
		Events: []string{eventID},
	}
	body, _ := json.Marshal(reqBody)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/dismsg/status", bytes.NewBuffer(body))
	req.Header.Set("Pubkey", testPubkey)
	resp := httptest.NewRecorder()

	router.ServeHTTP(resp, req)

	var result res.Result[res.GetDisappearingMessageStatusResponse]
	err := json.Unmarshal(resp.Body.Bytes(), &result)
	require.NoError(t, err)
	if result.Code != 0 {
		t.Logf("Response body: %s", resp.Body.String())
		t.Logf("Result code: %d, msg: %s", result.Code, result.Msg)
	}
	assert.Equal(t, 0, result.Code)

	// Find the corresponding message status in the result array
	for _, status := range result.Data.Results {
		if status.ID == eventID {
			return status
		}
	}
	t.Fatalf("Failed to find status for event ID: %s", eventID)
	return res.MessageStatusResult{}
}

// Helper: update the message status
func updateMessageStatus(t *testing.T, router *gin.Engine, eventID string, burnAt time.Time) res.MessageStatusResult {
	reqBody := req.UpdateDisappearingMessageStatusRequest{
		Events: []req.DisappearingMessageOpenEvent{
			{
				ID:     eventID,
				BurnAt: burnAt.Unix(),
			},
		},
	}
	body, _ := json.Marshal(reqBody)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/dismsg/open", bytes.NewBuffer(body))
	req.Header.Set("Pubkey", testPubkey)
	resp := httptest.NewRecorder()

	router.ServeHTTP(resp, req)

	var result res.Result[res.UpdateDisappearingMessageStatusResponse]
	err := json.Unmarshal(resp.Body.Bytes(), &result)
	require.NoError(t, err)
	assert.Equal(t, 0, result.Code)

	// Find the corresponding message status in the result array
	for _, status := range result.Data.Results {
		if status.ID == eventID {
			return status
		}
	}
	t.Fatalf("Failed to find status for event ID: %s", eventID)
	return res.MessageStatusResult{}
}

func TestDisappearingMessageFlow(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router, client, ctx, cleanup := setupTestEnv(t)
	defer cleanup()

	baseTime := time.Now()
	const ttl = time.Hour

	// Define the test scenarios
	testCases := []struct {
		name     string
		setup    func(t *testing.T) // prepare test data
		validate func(t *testing.T) // verify test results
	}{
		{
			name: "unread valid message",
			setup: func(t *testing.T) {
				_, err := client.DisappearingMessage.Create().
					SetEventID("unread-valid").
					SetTTLSeconds(int(ttl.Seconds())).
					SetExpiration(baseTime.Add(ttl)).
					SetCreatedAt(baseTime).
					Save(ctx)
				require.NoError(t, err)
			},
			validate: func(t *testing.T) {
				// Verify status retrieval
				status := getMessageStatus(t, router, "unread-valid")
				assert.Equal(t, res.StateUnread, status.State)

				// Make sure the JSON response does not contain the burnAt field
				reqBody := req.GetDisappearingMessageStatusRequest{
					Events: []string{"unread-valid"},
				}
				body, _ := json.Marshal(reqBody)
				req := httptest.NewRequest(http.MethodPost, "/api/v1/dismsg/status", bytes.NewBuffer(body))
				req.Header.Set("Pubkey", testPubkey)
				resp := httptest.NewRecorder()
				router.ServeHTTP(resp, req)

				// Decode the JSON response and verify
				var respMap map[string]interface{}
				err := json.Unmarshal(resp.Body.Bytes(), &respMap)
				require.NoError(t, err)
				data := respMap["data"].(map[string]interface{})
				results := data["results"].([]interface{})
				result := results[0].(map[string]interface{})
				_, hasBurnAt := result["burnAt"]
				assert.False(t, hasBurnAt, "the response for an unread message should not contain the burnAt field")

				// Verify status update
				updateResult := updateMessageStatus(t, router, "unread-valid", baseTime.Add(ttl/2))
				assert.Equal(t, res.StateRead, updateResult.State)
				require.NotNil(t, updateResult.BurnAt)
				assert.Equal(t, baseTime.Add(ttl/2).Unix(), *updateResult.BurnAt)
			},
		},
		{
			name: "expired message",
			setup: func(t *testing.T) {
				_, err := client.DisappearingMessage.Create().
					SetEventID("expired").
					SetTTLSeconds(int(ttl.Seconds())).
					SetExpiration(baseTime.Add(-ttl)).
					SetCreatedAt(baseTime.Add(-2 * ttl)).
					Save(ctx)
				require.NoError(t, err)
			},
			validate: func(t *testing.T) {
				// Verify status retrieval
				status := getMessageStatus(t, router, "expired")
				assert.Equal(t, res.StateExpired, status.State)
				assert.Nil(t, status.BurnAt)

				// Verify status update
				result := updateMessageStatus(t, router, "expired", baseTime.Add(ttl))
				assert.Equal(t, res.StateExpired, result.State)
				assert.Nil(t, result.BurnAt)
			},
		},
		{
			name: "read and unexpired message",
			setup: func(t *testing.T) {
				// Create the message
				_, err := client.DisappearingMessage.Create().
					SetEventID("read-valid").
					SetTTLSeconds(int(ttl.Seconds())).
					SetExpiration(baseTime.Add(ttl)).
					SetCreatedAt(baseTime).
					Save(ctx)
				require.NoError(t, err)

				// Create the read status
				burnAt := baseTime.Add(30 * time.Minute)
				_, err = client.DisappearingMessageUserStatus.Create().
					SetEventID("read-valid").
					SetUserPubkey(testPubkey).
					SetCreatedAt(baseTime).
					SetBurnAt(burnAt).
					Save(ctx)
				require.NoError(t, err)
			},
			validate: func(t *testing.T) {
				// Verify status retrieval
				status := getMessageStatus(t, router, "read-valid")
				assert.Equal(t, res.StateRead, status.State)
				require.NotNil(t, status.BurnAt)
				assert.Equal(t, baseTime.Add(30*time.Minute).Unix(), *status.BurnAt)

				// Verify that a read message cannot be updated
				result := updateMessageStatus(t, router, "read-valid", baseTime.Add(ttl))
				assert.Equal(t, res.StateRead, result.State)
				require.NotNil(t, result.BurnAt)
				assert.Equal(t, baseTime.Add(30*time.Minute).Unix(), *result.BurnAt)
			},
		},
		{
			name: "read message with expired burn_at",
			setup: func(t *testing.T) {
				// Create the message
				_, err := client.DisappearingMessage.Create().
					SetEventID("read-expired-burn").
					SetTTLSeconds(int(ttl.Seconds())).
					SetExpiration(baseTime.Add(ttl)).
					SetCreatedAt(baseTime).
					Save(ctx)
				require.NoError(t, err)

				// Create an expired read status
				expiredBurnAt := baseTime.Add(-30 * time.Minute)
				_, err = client.DisappearingMessageUserStatus.Create().
					SetEventID("read-expired-burn").
					SetUserPubkey(testPubkey).
					SetCreatedAt(baseTime.Add(-ttl)).
					SetBurnAt(expiredBurnAt).
					Save(ctx)
				require.NoError(t, err)
			},
			validate: func(t *testing.T) {
				// Verify status retrieval
				status := getMessageStatus(t, router, "read-expired-burn")
				assert.Equal(t, res.StateExpired, status.State)
				assert.Nil(t, status.BurnAt)

				// Verify status update
				result := updateMessageStatus(t, router, "read-expired-burn", baseTime.Add(ttl))
				assert.Equal(t, res.StateExpired, result.State)
				assert.Nil(t, result.BurnAt)
			},
		},
		{
			name: "message with burn_at greater than expiration",
			setup: func(t *testing.T) {
				_, err := client.DisappearingMessage.Create().
					SetEventID("late-burn").
					SetTTLSeconds(int(ttl.Seconds())).
					SetExpiration(baseTime.Add(30 * time.Minute)).
					SetCreatedAt(baseTime).
					Save(ctx)
				require.NoError(t, err)
			},
			validate: func(t *testing.T) {
				// Verify status retrieval
				status := getMessageStatus(t, router, "late-burn")
				assert.Equal(t, res.StateUnread, status.State)
				assert.Nil(t, status.BurnAt)

				// Verify status update (burn_at later than expiration)
				result := updateMessageStatus(t, router, "late-burn", baseTime.Add(ttl))
				assert.Equal(t, res.StateExpired, result.State)
				assert.Nil(t, result.BurnAt)
			},
		},
		{
			name: "independent status for multiple users",
			setup: func(t *testing.T) {
				// Create two test messages
				for _, id := range []string{"multi-user-1", "multi-user-2"} {
					_, err := client.DisappearingMessage.Create().
						SetEventID(id).
						SetTTLSeconds(int(ttl.Seconds())).
						SetExpiration(baseTime.Add(time.Hour)).
						SetCreatedAt(baseTime).
						Save(ctx)
					require.NoError(t, err)
				}

				// User A reads the first message
				burnAt := baseTime.Add(30 * time.Minute)
				_, err := client.DisappearingMessageUserStatus.Create().
					SetEventID("multi-user-1").
					SetUserPubkey("user-A").
					SetCreatedAt(baseTime).
					SetBurnAt(burnAt).
					Save(ctx)
				require.NoError(t, err)
			},
			validate: func(t *testing.T) {
				// Verify user A's status
				reqA := httptest.NewRequest(http.MethodPost, "/api/v1/dismsg/status", bytes.NewBuffer([]byte(`{"events":["multi-user-1","multi-user-2"]}`)))
				reqA.Header.Set("Pubkey", "user-A")
				respA := httptest.NewRecorder()
				router.ServeHTTP(respA, reqA)

				var resultA res.Result[res.GetDisappearingMessageStatusResponse]
				err := json.Unmarshal(respA.Body.Bytes(), &resultA)
				require.NoError(t, err)

				// Check user A's message status
				var status1Found, status2Found bool
				for _, status := range resultA.Data.Results {
					switch status.ID {
					case "multi-user-1":
						assert.Equal(t, res.StateRead, status.State)
						status1Found = true
					case "multi-user-2":
						assert.Equal(t, res.StateUnread, status.State)
						status2Found = true
					}
				}
				assert.True(t, status1Found && status2Found, "not all message statuses were found")

				// Verify user B's status
				reqB := httptest.NewRequest(http.MethodPost, "/api/v1/dismsg/status", bytes.NewBuffer([]byte(`{"events":["multi-user-1","multi-user-2"]}`)))
				reqB.Header.Set("Pubkey", "user-B")
				respB := httptest.NewRecorder()
				router.ServeHTTP(respB, reqB)

				var resultB res.Result[res.GetDisappearingMessageStatusResponse]
				err = json.Unmarshal(respB.Body.Bytes(), &resultB)
				require.NoError(t, err)

				// Check user B's message status
				status1Found, status2Found = false, false
				for _, status := range resultB.Data.Results {
					switch status.ID {
					case "multi-user-1":
						assert.Equal(t, res.StateUnread, status.State)
						status1Found = true
					case "multi-user-2":
						assert.Equal(t, res.StateUnread, status.State)
						status2Found = true
					}
				}
				assert.True(t, status1Found && status2Found, "not all message statuses were found")

				// User B opens the message
				burnAtB := baseTime.Add(45 * time.Minute)
				resultOpen := updateMessageStatus(t, router, "multi-user-1", burnAtB)
				assert.Equal(t, res.StateRead, resultOpen.State)
				require.NotNil(t, resultOpen.BurnAt)
				assert.Equal(t, burnAtB.Unix(), *resultOpen.BurnAt)
			},
		},
		{
			name: "duplicate event ID",
			setup: func(t *testing.T) {
				_, err := client.DisappearingMessage.Create().
					SetEventID("duplicate-msg").
					SetTTLSeconds(int(ttl.Seconds())).
					SetExpiration(baseTime.Add(time.Hour)).
					SetCreatedAt(baseTime).
					Save(ctx)
				require.NoError(t, err)
			},
			validate: func(t *testing.T) {
				// Send a request containing duplicate IDs
				requestEvents := []string{"duplicate-msg", "other-msg", "duplicate-msg", "duplicate-msg"}
				reqBody := req.GetDisappearingMessageStatusRequest{
					Events: requestEvents,
				}
				body, _ := json.Marshal(reqBody)
				req := httptest.NewRequest(http.MethodPost, "/api/v1/dismsg/status", bytes.NewBuffer(body))
				req.Header.Set("Pubkey", testPubkey)
				resp := httptest.NewRecorder()
				router.ServeHTTP(resp, req)

				var result res.Result[res.GetDisappearingMessageStatusResponse]
				err := json.Unmarshal(resp.Body.Bytes(), &result)
				require.NoError(t, err)
				assert.Equal(t, 0, result.Code)

				// Verify that duplicate IDs are deduplicated in the result and the status is consistent
				duplicateMsgCount := 0
				for _, status := range result.Data.Results {
					if status.ID == "duplicate-msg" {
						duplicateMsgCount++
						assert.Equal(t, res.StateUnread, status.State)
					}
				}
				assert.Equal(t, 1, duplicateMsgCount, "duplicate-msg should appear only once in the result")

				// Send an update request containing duplicate IDs
				updateEvents := []map[string]interface{}{
					{"id": "duplicate-msg", "burnAt": baseTime.Add(30 * time.Minute).Unix()},
					{"id": "other-msg", "burnAt": baseTime.Add(35 * time.Minute).Unix()},
					{"id": "duplicate-msg", "burnAt": baseTime.Add(40 * time.Minute).Unix()},
				}
				updateBody, _ := json.Marshal(map[string]interface{}{
					"events": updateEvents,
				})
				updateReq := httptest.NewRequest(http.MethodPost, "/api/v1/dismsg/open", bytes.NewBuffer(updateBody))
				updateReq.Header.Set("Pubkey", testPubkey)
				updateResp := httptest.NewRecorder()
				router.ServeHTTP(updateResp, updateReq)

				var updateResult res.Result[res.UpdateDisappearingMessageStatusResponse]
				err = json.Unmarshal(updateResp.Body.Bytes(), &updateResult)
				require.NoError(t, err)
				assert.Equal(t, 0, updateResult.Code)

				// Find the status of duplicate-msg in the result
				var found bool
				for _, status := range updateResult.Data.Results {
					if status.ID == "duplicate-msg" {
						assert.Equal(t, res.StateRead, status.State)
						require.NotNil(t, status.BurnAt)
						assert.Equal(t, baseTime.Add(30*time.Minute).Unix(), *status.BurnAt)
						found = true
						break
					}
				}
				assert.True(t, found, "status of duplicate-msg not found")
			},
		},
		{
			name: "trying to update to a burn_at beyond expiration when a valid burn_at already exists",
			setup: func(t *testing.T) {
				// Create the message
				_, err := client.DisappearingMessage.Create().
					SetEventID("valid-status-late-update").
					SetTTLSeconds(int(ttl.Seconds())).
					SetExpiration(baseTime.Add(time.Hour)).
					SetCreatedAt(baseTime).
					Save(ctx)
				require.NoError(t, err)

				// Create a valid read status
				validBurnAt := baseTime.Add(30 * time.Minute)
				_, err = client.DisappearingMessageUserStatus.Create().
					SetEventID("valid-status-late-update").
					SetUserPubkey(testPubkey).
					SetCreatedAt(baseTime).
					SetBurnAt(validBurnAt).
					Save(ctx)
				require.NoError(t, err)
			},
			validate: func(t *testing.T) {
				// Verify the current status
				status := getMessageStatus(t, router, "valid-status-late-update")
				assert.Equal(t, res.StateRead, status.State)
				require.NotNil(t, status.BurnAt)
				expectedBurnAt := baseTime.Add(30 * time.Minute)
				assert.Equal(t, expectedBurnAt.Unix(), *status.BurnAt)

				// Try to update to a burn_at beyond expiration
				lateBurnAt := baseTime.Add(2 * time.Hour) // beyond expiration
				result := updateMessageStatus(t, router, "valid-status-late-update", lateBurnAt)
				// The original valid burn_at should be kept
				assert.Equal(t, res.StateRead, result.State)
				require.NotNil(t, result.BurnAt)
				assert.Equal(t, expectedBurnAt.Unix(), *result.BurnAt)
			},
		},
		{
			name: "status changes of a short-TTL message before and after burn_at",
			setup: func(t *testing.T) {
				_, err := client.DisappearingMessage.Create().
					SetEventID("short-ttl").
					SetTTLSeconds(10). // TTL of 10 seconds
					SetExpiration(baseTime.Add(20 * time.Second)).
					SetCreatedAt(baseTime).
					Save(ctx)
				require.NoError(t, err)
			},
			validate: func(t *testing.T) {
				// First status update
				burnAt := baseTime.Add(10 * time.Second)
				result := updateMessageStatus(t, router, "short-ttl", burnAt)
				assert.Equal(t, res.StateRead, result.State)
				require.NotNil(t, result.BurnAt)
				assert.Equal(t, burnAt.Unix(), *result.BurnAt)

				// Verify status (before burn_at)
				status := getMessageStatus(t, router, "short-ttl")
				assert.Equal(t, res.StateRead, status.State)
				require.NotNil(t, status.BurnAt)
				assert.Equal(t, burnAt.Unix(), *status.BurnAt)

				// Wait for burn_at to pass
				time.Sleep(11 * time.Second)

				// Verify status (after burn_at)
				status = getMessageStatus(t, router, "short-ttl")
				assert.Equal(t, res.StateExpired, status.State)
				assert.Nil(t, status.BurnAt)

				// Update the status again; it should return expired with no burnAt
				result = updateMessageStatus(t, router, "short-ttl", baseTime.Add(time.Minute))
				assert.Equal(t, res.StateExpired, result.State)
				assert.Nil(t, result.BurnAt)
			},
		},
		{
			name: "nonexistent message",
			setup: func(t *testing.T) {
				// No data needs to be set up
			},
			validate: func(t *testing.T) {
				// Note: the SQLite test environment has no relay.event table, so the query will fail
				// On failure it returns unread (keeping the message, to avoid deleting by mistake) and triggers a high-priority Slack alert
				// This matches production behaviour: relay query failure -> unread + alert

				// Verify status retrieval
				status := getMessageStatus(t, router, "non-exist")
				assert.Equal(t, res.StateUnread, status.State)
				assert.Nil(t, status.BurnAt)

				// Verify status update
				result := updateMessageStatus(t, router, "non-exist", baseTime.Add(ttl))
				assert.Equal(t, res.StateUnread, result.State)
				assert.Nil(t, result.BurnAt)
			},
		},
	}

	// Run the test cases
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			tc.setup(t)
			tc.validate(t)
		})
	}

	// Verify edge cases
	t.Run("Events exceed 100", func(t *testing.T) {
		events := make([]string, 101)
		for i := range events {
			events[i] = fmt.Sprintf("event-%d", i)
		}

		reqBody := req.GetDisappearingMessageStatusRequest{
			Events: events,
		}

		body, _ := json.Marshal(reqBody)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/dismsg/status", bytes.NewBuffer(body))
		req.Header.Set("Pubkey", testPubkey)
		resp := httptest.NewRecorder()

		router.ServeHTTP(resp, req)

		var result res.Result[res.GetDisappearingMessageStatusResponse]
		err := json.Unmarshal(resp.Body.Bytes(), &result)
		require.NoError(t, err)
		assert.Equal(t, 0, result.Code)
		assert.Equal(t, 100, len(result.Data.Results)) // verify that only the first 100 were returned
	})

	t.Run("Events contain duplicate IDs", func(t *testing.T) {
		// Create an event list containing duplicate IDs
		events := make([]string, 50)
		for i := range events {
			// Make every even-indexed ID repeat once
			events[i] = fmt.Sprintf("event-%d", i/2)
		}

		reqBody := req.GetDisappearingMessageStatusRequest{
			Events: events,
		}

		body, _ := json.Marshal(reqBody)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/dismsg/status", bytes.NewBuffer(body))
		req.Header.Set("Pubkey", testPubkey)
		resp := httptest.NewRecorder()

		router.ServeHTTP(resp, req)

		var result res.Result[res.GetDisappearingMessageStatusResponse]
		err := json.Unmarshal(resp.Body.Bytes(), &result)
		require.NoError(t, err)
		assert.Equal(t, xerror.Success.Code, result.Code)

		// Verify the result
		assert.Equal(t, 25, len(result.Data.Results), "should return 25 distinct results")

		// Verify that there are no duplicate event IDs
		seenIDs := make(map[string]bool)
		for _, status := range result.Data.Results {
			if seenIDs[status.ID] {
				t.Errorf("found duplicate event ID: %s", status.ID)
			}
			seenIDs[status.ID] = true
		}

		// Verify that the returned IDs are the correct distinct event IDs
		for i := 0; i < 25; i++ {
			expectedID := fmt.Sprintf("event-%d", i)
			assert.True(t, seenIDs[expectedID], "missing expected event ID: %s", expectedID)
		}
	})

	t.Run("missing Pubkey", func(t *testing.T) {
		reqBody := req.GetDisappearingMessageStatusRequest{
			Events: []string{"valid-msg"},
		}
		body, _ := json.Marshal(reqBody)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/dismsg/status", bytes.NewBuffer(body))
		resp := httptest.NewRecorder()

		router.ServeHTTP(resp, req)

		var result res.Result[any]
		err := json.Unmarshal(resp.Body.Bytes(), &result)
		require.NoError(t, err)
		assert.Equal(t, xerror.InvalidRequestHeaderError.Code, result.Code)
	})
}
