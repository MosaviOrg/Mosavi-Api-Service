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
	"strings"
	"testing"

	"entgo.io/ent/dialect"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent_user"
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

// getUserProfilesByPubkeys integration test
// Use SQLite instead of PG to build the full chain ent_user -> Repo -> Service -> Controller -> gin.
// Test cases CASE-001~008 of getUserProfilesByPubkeys (POST /internal/v1/users/profiles).

const (
	pubkeyA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	pubkeyB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	pubkeyX = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	pubkeyY = "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"
)

type userProfileTestEnv struct {
	router  *gin.Engine
	client  *ent_user.Client
	rawDB   *sql.DB
	cleanup func()
}

// setupUserProfileTestEnv builds a SQLite-backed ent_user client and the full routing chain.
func setupUserProfileTestEnv(t *testing.T) *userProfileTestEnv {
	t.Helper()
	gin.SetMode(gin.TestMode)

	testDir := "test"
	require.NoError(t, os.MkdirAll(testDir, 0755))
	dbPath := filepath.Join(testDir, fmt.Sprintf("user_profile_%s.db", t.Name()))
	dbPath = strings.ReplaceAll(dbPath, "/", "_")
	_ = os.Remove(dbPath)

	dsn := fmt.Sprintf("file:%s?cache=shared&_fk=1", dbPath)
	client, err := ent_user.Open(dialect.SQLite, dsn)
	require.NoError(t, err)
	require.NoError(t, client.Schema.Create(context.Background()))

	rawDB, err := sql.Open("sqlite3", dsn)
	require.NoError(t, err)

	userDB := &infra.MosaviUserDBClient{Client: client, RawDB: rawDB}
	r := repo.NewUserProfileRepo(userDB, config.Env{})
	svc := service.NewUserProfileInternalService(r)

	ctrl := &UserProfileInternalController{UserProfileInternalService: svc}

	engine := gin.New()
	grp := engine.Group("/internal/v1")
	grp.POST("/users/profiles", ctrl.GetUserProfilesByPubkeys)

	return &userProfileTestEnv{
		router: engine,
		client: client,
		rawDB:  rawDB,
		cleanup: func() {
			_ = rawDB.Close()
			_ = client.Close()
			_ = os.Remove(dbPath)
		},
	}
}

// seedProfile writes one record into user_profile.
func seedProfile(t *testing.T, client *ent_user.Client, pubkey, name string, deleted *bool, createdAt int64) {
	t.Helper()
	b := client.UserProfile.Create().
		SetID(pubkey).
		SetName(name).
		SetAvatar("avatar-" + name).
		SetAbout("about-" + name).
		SetNip05(name + "@example.com").
		SetLud16(name + "@wallet").
		SetGender("x").
		SetLocation("loc-" + name).
		SetCreatedAt(createdAt)
	if deleted != nil {
		b = b.SetDeleted(*deleted)
	}
	_, err := b.Save(context.Background())
	require.NoError(t, err)
}

// doRequest sends the request and parses the response body.
func doRequest(t *testing.T, env *userProfileTestEnv, body any) (int, res.Result[res.GetUserProfilesResponse]) {
	t.Helper()
	raw, err := json.Marshal(body)
	require.NoError(t, err)

	httpReq := httptest.NewRequest(http.MethodPost, "/internal/v1/users/profiles", bytes.NewBuffer(raw))
	httpReq.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	env.router.ServeHTTP(rec, httpReq)

	var result res.Result[res.GetUserProfilesResponse]
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
	return rec.Code, result
}

// CASE-001 all hit
func TestGetUserProfilesByPubkeys_AllHit(t *testing.T) {
	env := setupUserProfileTestEnv(t)
	defer env.cleanup()
	seedProfile(t, env.client, pubkeyA, "alice", nil, 1714046400)
	seedProfile(t, env.client, pubkeyB, "bob", nil, 1714046401)

	_, result := doRequest(t, env, req.GetUserProfilesParams{Pubkeys: []string{pubkeyA, pubkeyB}})

	assert.Equal(t, 0, result.Code)
	require.Len(t, result.Data.Profiles, 2)

	byPubkey := map[string]*res.GetUserProfileResponse{}
	for _, p := range result.Data.Profiles {
		byPubkey[p.Pubkey] = p
	}
	a := byPubkey[pubkeyA]
	require.NotNil(t, a)
	assert.Equal(t, "alice", a.Name)
	assert.Equal(t, "avatar-alice", a.Avatar)
	assert.Equal(t, "about-alice", a.About)
	assert.Equal(t, "alice@example.com", a.Nip05)
	assert.Equal(t, "alice@wallet", a.Lud16)
	assert.Equal(t, "x", a.Gender)
	assert.Equal(t, "loc-alice", a.Location)
	assert.Equal(t, int64(1714046400), a.CreatedAt)
	assert.NotNil(t, byPubkey[pubkeyB])
}

// CASE-002 partial hit (misses are omitted)
func TestGetUserProfilesByPubkeys_PartialHit(t *testing.T) {
	env := setupUserProfileTestEnv(t)
	defer env.cleanup()
	seedProfile(t, env.client, pubkeyA, "alice", nil, 1714046400)

	_, result := doRequest(t, env, req.GetUserProfilesParams{Pubkeys: []string{pubkeyA, pubkeyX}})

	assert.Equal(t, 0, result.Code)
	require.Len(t, result.Data.Profiles, 1)
	assert.Equal(t, pubkeyA, result.Data.Profiles[0].Pubkey)
}

// CASE-003 none hit (an empty array is still a success; JSON serializes it as [] rather than null)
func TestGetUserProfilesByPubkeys_AllMiss(t *testing.T) {
	env := setupUserProfileTestEnv(t)
	defer env.cleanup()

	httpReq := httptest.NewRequest(http.MethodPost, "/internal/v1/users/profiles",
		bytes.NewBufferString(fmt.Sprintf(`{"pubkeys":["%s","%s"]}`, pubkeyX, pubkeyY)))
	httpReq.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	env.router.ServeHTTP(rec, httpReq)

	assert.Contains(t, rec.Body.String(), `"profiles":[]`)
	assert.NotContains(t, rec.Body.String(), `"profiles":null`)

	var result res.Result[res.GetUserProfilesResponse]
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
	assert.Equal(t, 0, result.Code)
	assert.NotNil(t, result.Data.Profiles)
	assert.Len(t, result.Data.Profiles, 0)
}

// CASE-004 pubkeys is empty -> parameter validation fails
func TestGetUserProfilesByPubkeys_EmptyPubkeys(t *testing.T) {
	env := setupUserProfileTestEnv(t)
	defer env.cleanup()

	_, result := doRequest(t, env, req.GetUserProfilesParams{Pubkeys: []string{}})

	assert.Contains(t, []int{
		xerror.RequestParamsFormatError.Code,
		xerror.RequestParamsValidateError.Code,
	}, result.Code, "empty pubkeys should return the parameter validation error code")
}

// CASE-005 over the limit (101) -> parameter validation fails
func TestGetUserProfilesByPubkeys_OverLimit(t *testing.T) {
	env := setupUserProfileTestEnv(t)
	defer env.cleanup()

	pubkeys := make([]string, 101)
	for i := range pubkeys {
		pubkeys[i] = pubkeyA
	}
	_, result := doRequest(t, env, req.GetUserProfilesParams{Pubkeys: pubkeys})

	assert.Contains(t, []int{
		xerror.RequestParamsFormatError.Code,
		xerror.RequestParamsValidateError.Code,
	}, result.Code, "exceeding the limit should return the parameter validation error code")
}

// CASE-006 an element is not 64HEX -> parameter validation fails
func TestGetUserProfilesByPubkeys_InvalidHex(t *testing.T) {
	env := setupUserProfileTestEnv(t)
	defer env.cleanup()

	_, result := doRequest(t, env, req.GetUserProfilesParams{Pubkeys: []string{"abc"}})

	assert.Contains(t, []int{
		xerror.RequestParamsFormatError.Code,
		xerror.RequestParamsValidateError.Code,
	}, result.Code, "a non-64HEX element should return the parameter validation error code")
}

// CASE-007 DB query failure -> 6601 (close the underlying connection to force the query to fail)
func TestGetUserProfilesByPubkeys_DBError(t *testing.T) {
	env := setupUserProfileTestEnv(t)
	defer env.cleanup()

	// Close the ent_user client so that later Queries fail
	require.NoError(t, env.client.Close())

	_, result := doRequest(t, env, req.GetUserProfilesParams{Pubkeys: []string{pubkeyA}})

	assert.Equal(t, xerror.UserProfileQueryFailure.Code, result.Code)
}

// CASE-008 deleted field passes through
func TestGetUserProfilesByPubkeys_DeletedPassthrough(t *testing.T) {
	env := setupUserProfileTestEnv(t)
	defer env.cleanup()
	deleted := true
	seedProfile(t, env.client, pubkeyA, "alice", &deleted, 1714046400)

	_, result := doRequest(t, env, req.GetUserProfilesParams{Pubkeys: []string{pubkeyA}})

	assert.Equal(t, 0, result.Code)
	require.Len(t, result.Data.Profiles, 1)
	require.NotNil(t, result.Data.Profiles[0].Deleted)
	assert.True(t, *result.Data.Profiles[0].Deleted)
}
