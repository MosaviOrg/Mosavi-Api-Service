package controller

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// GET /api/v1/ephemeral/:type/:chat_id answers only participants of the conversation and trusted services. Anyone else
// gets exactly the answer of a conversation that has no configuration.

const secPkBob = "8e2a0f3c7b1d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7"

func secDMChatID(a, b string) string {
	if a > b {
		a, b = b, a
	}
	sum := sha256.Sum256([]byte(a + b))
	return hex.EncodeToString(sum[:])
}

func TestEphemeralGetConfig_ParticipantsOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)

	client, err := ent.Open(dialect.SQLite, "file:ephemeral_read_sec?mode=memory&cache=shared&_fk=1")
	require.NoError(t, err)
	defer client.Close()
	ctx := context.Background()
	require.NoError(t, client.Schema.Create(ctx))

	chatAB := secDMChatID(secPkAlice, secPkBob)
	now := time.Now()
	client.ChatEphemeralConfig.Create().SetType("dm").SetChatID(chatAB).SetEnabled(true).SetTTLSecs(300).
		SetCreatedAt(now.UnixMilli()).SetUpdatedAt(now.UnixMilli()).SaveX(ctx)
	client.ChatEphemeralConfig.Create().SetType("group").SetChatID("g1").SetEnabled(true).SetTTLSecs(60).
		SetCreatedAt(now.UnixMilli()).SetUpdatedAt(now.UnixMilli()).SaveX(ctx)
	for _, m := range []string{secPkAlice, secPkBob} {
		client.GroupCurrentMember.Create().SetGroupID("g1").SetMemberPubkey(m).SetCreatedAt(now).SetUpdatedAt(now).SaveX(ctx)
	}
	client.GroupCurrentMember.Create().SetGroupID("g2").SetMemberPubkey(secPkAlice).SetCreatedAt(now).SetUpdatedAt(now).SaveX(ctx)

	var env config.Env
	env.Relays.MossApiRequestPubkey = secPkService
	env.Basic.TrustedServicePubkeys = []string{secPkExtraSvc}
	db := &infra.MossDBClient{Client: client}

	engine := gin.New()
	RegisterChatEphemeralConfig(ChatEphemeralConfig{
		Route:         engine.Group("/api/v1"),
		RouteInternal: engine.Group("/api/v1/internal"),
		Service: service.NewChatEphemeralConfigService(repo.NewChatEphemeralConfigRepo(db, nil), repo.NewAdminKeyRepo(db),
			repo.NewGroupBotRepo(db, nil), env),
		Env: env,
	})

	dmURL := "/api/v1/ephemeral/dm/" + chatAB
	allowed := []struct {
		name, url, pubkey string
		ttl               float64
	}{
		{"dm participant", dmURL + "?peerPubkey=" + secPkBob, secPkAlice, 300},
		{"dm other participant", dmURL + "?peerPubkey=" + secPkAlice, secPkBob, 300},
		{"dm trusted service", dmURL, secPkService, 300},
		{"dm additional trusted service", dmURL, secPkExtraSvc, 300},
		{"group member", "/api/v1/ephemeral/group/g1", secPkBob, 60},
		{"group trusted service", "/api/v1/ephemeral/group/g1", secPkService, 60},
	}
	for _, tc := range allowed {
		status, result := secDoGet(t, engine, tc.url, tc.pubkey)
		assert.Equal(t, http.StatusOK, status, tc.name)
		assert.Equal(t, 0, result.Code, tc.name)
		data, ok := result.Data.(map[string]any)
		require.True(t, ok, "%s: data = %#v", tc.name, result.Data)
		assert.Equal(t, tc.ttl, data["ttlSecs"], tc.name)
		assert.Equal(t, true, data["enabled"], tc.name)
	}

	// The reference answer: a participant asking about a conversation that has no configuration
	_, notFound := secDoGet(t, engine, "/api/v1/ephemeral/dm/"+secDMChatID(secPkAlice, secPkEve)+"?peerPubkey="+secPkEve, secPkAlice)
	assert.Equal(t, xerror.EphemeralConfigNotFound.Code, notFound.Code)
	_, groupNotFound := secDoGet(t, engine, "/api/v1/ephemeral/group/g2", secPkAlice)
	assert.Equal(t, notFound, groupNotFound)

	denied := []struct{ name, url, pubkey string }{
		{"dm third party naming a participant", dmURL + "?peerPubkey=" + secPkBob, secPkEve},
		{"dm third party naming itself", dmURL + "?peerPubkey=" + secPkEve, secPkEve},
		{"group non-member", "/api/v1/ephemeral/group/g1", secPkEve},
		{"unknown group", "/api/v1/ephemeral/group/g-unknown", secPkEve},
	}
	for _, tc := range denied {
		status, result := secDoGet(t, engine, tc.url, tc.pubkey)
		assert.Equal(t, http.StatusOK, status, tc.name)
		assert.Equal(t, notFound, result, "%s must look like a conversation without configuration", tc.name)
	}

	// A direct-chat read without peerPubkey cannot be authorized; the answer depends only on the request
	_, result := secDoGet(t, engine, dmURL, secPkEve)
	assert.Equal(t, xerror.EphemeralPeerPubkeyRequired.Code, result.Code)
	_, result = secDoGet(t, engine, dmURL, secPkAlice)
	assert.Equal(t, xerror.EphemeralPeerPubkeyRequired.Code, result.Code)
}
