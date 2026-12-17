package util

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/controller"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
	httpserver "github.com/MosaviOrg/Mosavi-Api-Service/internal/server/http"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/server/http/router"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/service"
)

// WireEngine wires the real API-002 stack by hand: a real engine + route groups (with middleware) + the real
// controller/service/repo, bound to the given userDB and relay configuration. redis is passed as nil (cache invalidation is skipped, best-effort).
func WireEngine(cfg config.Env, userDB *infra.MosaviUserDBClient) *gin.Engine {
	engine := httpserver.Create(cfg)
	groups := router.CreateGroups(engine, cfg)
	r := repo.NewUserProfileRepo(userDB, cfg)
	svc := service.NewUserProfileService(r, cfg, nil)
	controller.RegisterUserProfile(controller.UserProfileController{
		UserProfileService: svc,
		Route:              groups.ApiV1,
	})
	return engine
}

// CallAPI sends a request to the engine through httptest and returns the HTTP status and the response body.
func CallAPI(t *testing.T, engine *gin.Engine, method, path string, headers map[string]string, body []byte) (int, []byte) {
	t.Helper()
	httpReq := httptest.NewRequest(method, path, bytes.NewReader(body))
	httpReq.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		httpReq.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httpReq)
	return rec.Code, rec.Body.Bytes()
}

// ---- fixture loading and assertions (aligned with the input/output structure of the channel project's ita) ----

// LoadRequest reads <caseDir>/input/request.json (the HTTP request body).
func LoadRequest(t *testing.T, caseDir string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(caseDir, "input", "request.json"))
	require.NoError(t, err, "read request.json")
	return b
}

// RunSeedSQL executes <caseDir>/input/data.sql (precondition data, skipped if the file does not exist).
func RunSeedSQL(t *testing.T, db *sql.DB, caseDir string) {
	t.Helper()
	path := filepath.Join(caseDir, "input", "data.sql")
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return
	}
	require.NoError(t, err, "read data.sql")
	if len(bytes.TrimSpace(b)) == 0 {
		return
	}
	_, err = db.Exec(string(b))
	require.NoError(t, err, "execute data.sql")
}

// AssertResponse compares the code/msg of the response body with <caseDir>/output/response.json.
func AssertResponse(t *testing.T, caseDir string, got []byte) {
	t.Helper()
	expRaw, err := os.ReadFile(filepath.Join(caseDir, "output", "response.json"))
	require.NoError(t, err, "read response.json")

	type resp struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	var exp, act resp
	require.NoError(t, json.Unmarshal(expRaw, &exp), "parse the expected response")
	require.NoError(t, json.Unmarshal(got, &act), "parse the actual response")
	assert.Equal(t, exp.Code, act.Code, "response code")
	assert.Equal(t, exp.Msg, act.Msg, "response msg")
}

// AssertResultSQL executes <caseDir>/output/result.sql (DB state assertion, skipped if the file does not exist).
// Convention: result.sql returns a single row with a single boolean column ok, which must be true.
func AssertResultSQL(t *testing.T, db *sql.DB, caseDir string) {
	t.Helper()
	path := filepath.Join(caseDir, "output", "result.sql")
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return
	}
	require.NoError(t, err, "read result.sql")
	if len(bytes.TrimSpace(b)) == 0 {
		return
	}
	var ok bool
	require.NoError(t, db.QueryRow(string(b)).Scan(&ok), "execute result.sql")
	assert.True(t, ok, "the DB state assertion of result.sql should be true")
}

// TruncateProfiles clears the user profile table (isolation between cases).
// Unqualified table name: relies on the connection search_path resolving to this package's schema (see PG.Open).
func TruncateProfiles(t *testing.T, db *sql.DB) {
	t.Helper()
	_, err := db.Exec(`DELETE FROM user_profile`)
	require.NoError(t, err)
}
