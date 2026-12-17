package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"entgo.io/ent/dialect"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The QR-code join takes the new member from the verified Pubkey header; the legacy internal ephemeral route lets only trusted service keys through.

const (
	secPkAlice    = "430dd4a99110d6339433ffb36c5d1a400248f29e823d0ad87dd0c8861602791b"
	secPkEve      = "d75e6d3c481bee8c1f92bac20f7af4dfa6276046e456504c68f3b24ef634427a"
	secPkService  = "fb73dfb27cf3eaf4fde523476f9952e0909ea98691d93890a2a5c1fbe352ff25"
	secPkExtraSvc = "6e58c4c6d3f2565cd0346a52c937aea5ba610d66055a7e6d5c4ea155e4e2e66c"
)

func secDoGet(t *testing.T, engine *gin.Engine, url, pubkey string) (int, res.Result[any]) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, url, nil)
	if pubkey != "" {
		req.Header.Set("Pubkey", pubkey)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	var result res.Result[any]
	if rec.Code == http.StatusOK && rec.Body.Len() > 0 {
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
	}
	return rec.Code, result
}

// The checks happen before the service is called: the service is nil, so a missed check would panic
func TestJoinGroupByQRCode_PubkeyFromHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := &GroupChatController{}
	engine := gin.New()
	engine.GET("/api/v1/group/join", ctrl.JoinGroupByQRCode)

	base := "/api/v1/group/join?groupId=g1&createdAt=1800000000&sharedPubkey=" + secPkAlice + "&sig=abcd"

	cases := []struct {
		name     string
		url      string
		header   string
		wantCode int
	}{
		{"query pubkey of someone else", base + "&pubkey=" + secPkEve, secPkAlice, xerror.JoinGroupPubkeyMismatchError.Code},
		{"no Pubkey header", base + "&pubkey=" + secPkEve, "", xerror.InvalidRequestHeaderError.Code},
		{"malformed Pubkey header", base, "abc", xerror.InvalidRequestHeaderError.Code},
		{"missing groupId", "/api/v1/group/join?createdAt=1&sharedPubkey=x&sig=y", secPkAlice, xerror.RequestParamsFormatError.Code},
		{"bad createdAt", strings.Replace(base, "1800000000", "notanumber", 1), secPkAlice, xerror.RequestParamsFormatError.Code},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, result := secDoGet(t, engine, tc.url, tc.header)
			assert.Equal(t, http.StatusOK, status)
			assert.Equal(t, tc.wantCode, result.Code)
		})
	}
}

func TestEphemeralLegacyInternalPath_TrustedServiceOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var env config.Env
	env.Relays.MossApiRequestPubkey = secPkService
	ctrl := &ChatEphemeralConfig{Env: env}
	reached := false
	engine := gin.New()
	engine.GET("/api/v1/ephemeral/internal/group/:chat_id", ctrl.requireTrustedService, func(c *gin.Context) {
		reached = true
		c.Status(http.StatusNoContent)
	})

	for _, pk := range []string{"", secPkAlice, "not-hex"} {
		reached = false
		status, result := secDoGet(t, engine, "/api/v1/ephemeral/internal/group/g1", pk)
		assert.Equal(t, http.StatusOK, status, "pubkey=%q", pk)
		assert.Equal(t, xerror.GroupQueryForbidden.Code, result.Code, "pubkey=%q", pk)
		assert.False(t, reached, "pubkey=%q must not reach handler", pk)
	}

	reached = false
	status, _ := secDoGet(t, engine, "/api/v1/ephemeral/internal/group/g1", strings.ToUpper(secPkService))
	assert.Equal(t, http.StatusNoContent, status)
	assert.True(t, reached)
}

// Both group-service routes of the burn-after-reading configuration, as registered by RegisterChatEphemeralConfig,
// answer only trusted service keys: the legacy one under /api/v1/ephemeral/internal and the one under /api/v1/internal.
func TestEphemeralGroupServiceRoutes_TrustedServiceOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)

	client, err := ent.Open(dialect.SQLite, "file:ephemeral_routes_sec?mode=memory&cache=shared&_fk=1")
	require.NoError(t, err)
	defer client.Close()
	require.NoError(t, client.Schema.Create(context.Background()))

	var env config.Env
	env.Relays.MossApiRequestPubkey = secPkService
	env.Basic.TrustedServicePubkeys = []string{secPkExtraSvc}

	engine := gin.New()
	RegisterChatEphemeralConfig(ChatEphemeralConfig{
		Route:         engine.Group("/api/v1"),
		RouteInternal: engine.Group("/api/v1/internal"),
		Service:       service.NewChatEphemeralConfigService(repo.NewChatEphemeralConfigRepo(&infra.MossDBClient{Client: client}, nil), nil, nil, env),
		Env:           env,
	})

	for _, path := range []string{"/api/v1/ephemeral/internal/group/g1", "/api/v1/internal/ephemeral/group/g1"} {
		for _, pk := range []string{"", secPkAlice, "not-hex"} {
			status, result := secDoGet(t, engine, path, pk)
			assert.Equal(t, http.StatusOK, status, "%s pubkey=%q", path, pk)
			assert.Equal(t, xerror.GroupQueryForbidden.Code, result.Code, "%s pubkey=%q", path, pk)
			assert.Nil(t, result.Data, "%s pubkey=%q", path, pk)
		}
		for _, pk := range []string{strings.ToUpper(secPkService), secPkExtraSvc} {
			status, result := secDoGet(t, engine, path, pk)
			assert.Equal(t, http.StatusOK, status, "%s pubkey=%q", path, pk)
			assert.Equal(t, 0, result.Code, "%s pubkey=%q", path, pk)
			data, ok := result.Data.(map[string]any)
			require.True(t, ok, "%s pubkey=%q: data = %#v", path, pk, result.Data)
			assert.Equal(t, "g1", data["chatId"], "%s pubkey=%q", path, pk)
			assert.Equal(t, false, data["enabled"], "%s pubkey=%q", path, pk)
		}
	}
}
