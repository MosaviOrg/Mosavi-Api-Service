package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newChatMessageTestEngine() *gin.Engine {
	gin.SetMode(gin.TestMode)
	ctrl := &ChatMessageController{ChatMessageService: nil}
	engine := gin.New()
	engine.GET("/api/v1/chat/me/events/sync", ctrl.GetEventsSync)
	engine.GET("/api/v1/chat/me/messages", ctrl.GetChannelMessages)
	return engine
}

func doGet(t *testing.T, engine *gin.Engine, url string, withPubkey bool) res.Result[any] {
	t.Helper()
	httpReq := httptest.NewRequest(http.MethodGet, url, nil)
	if withPubkey {
		httpReq.Header.Set("pubkey", "my_pubkey")
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httpReq)
	assert.Equal(t, http.StatusOK, rec.Code)
	var result res.Result[any]
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
	return result
}

func TestChatMessage_MissingPubkeyHeader(t *testing.T) {
	engine := newChatMessageTestEngine()
	for _, url := range []string{
		"/api/v1/chat/me/events/sync?since=0",
		"/api/v1/chat/me/messages?since=0&chatId=a&direction=after&pageSize=20",
	} {
		got := doGet(t, engine, url, false)
		assert.Equal(t, xerror.InvalidRequestHeaderError.Code, got.Code, url)
	}
}

func TestChatMessage_InvalidQuery(t *testing.T) {
	engine := newChatMessageTestEngine()
	// All carry pubkey; QueryParser validation fails before reaching the service (4602)
	cases := map[string]string{
		"sync since negative":         "/api/v1/chat/me/events/sync?since=-1",
		"messages missing chatId":     "/api/v1/chat/me/messages?since=0&direction=after&pageSize=20",
		"messages invalid direction":  "/api/v1/chat/me/messages?since=0&chatId=a&direction=sideways&pageSize=20",
		"messages pageSize 0":         "/api/v1/chat/me/messages?since=0&chatId=a&direction=after&pageSize=0",
		"messages pageSize too large": "/api/v1/chat/me/messages?since=0&chatId=a&direction=after&pageSize=201",
	}
	for desc, url := range cases {
		t.Run(desc, func(t *testing.T) {
			got := doGet(t, engine, url, true)
			assert.Equal(t, xerror.RequestParamsValidateError.Code, got.Code, desc)
		})
	}
}
