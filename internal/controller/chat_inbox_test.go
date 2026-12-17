package controller

import (
	"bytes"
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

func newChatInboxTestEngine() *gin.Engine {
	gin.SetMode(gin.TestMode)
	ctrl := &ChatInboxController{ChatInboxService: nil}
	engine := gin.New()
	engine.POST("/api/v1/chat/me/inbox", ctrl.GetInbox)
	return engine
}

func TestChatInboxGetInbox_MissingPubkeyHeader(t *testing.T) {
	engine := newChatInboxTestEngine()

	body, _ := json.Marshal(map[string]any{
		"since":    0,
		"channels": []map[string]any{{"chatId": "abc", "lastReadAt": 0}},
	})
	httpReq := httptest.NewRequest(http.MethodPost, "/api/v1/chat/me/inbox", bytes.NewBuffer(body))
	httpReq.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httpReq)

	assert.Equal(t, http.StatusOK, rec.Code)
	var result res.Result[any]
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
	assert.Equal(t, xerror.InvalidRequestHeaderError.Code, result.Code)
}

func TestChatInboxGetInbox_InvalidBody(t *testing.T) {
	cases := map[string]string{
		"not JSON":              `not-json`,
		"since not a number":    `{"since":"x"}`,
		"channels not an array": `{"channels":"x"}`,
	}
	for desc, body := range cases {
		t.Run(desc, func(t *testing.T) {
			engine := newChatInboxTestEngine()

			httpReq := httptest.NewRequest(http.MethodPost, "/api/v1/chat/me/inbox", bytes.NewBufferString(body))
			httpReq.Header.Set("Content-Type", "application/json")
			httpReq.Header.Set("pubkey", "my_pubkey")
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, httpReq)

			assert.Equal(t, http.StatusOK, rec.Code)
			var result res.Result[any]
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
			assert.Equal(t, xerror.RequestParamsFormatError.Code, result.Code, desc)
		})
	}
}
