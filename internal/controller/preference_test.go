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

// missing pubkey header -> 4604 (returned before the service; the service is passed as nil).
func TestGetMyPreferences_MissingPubkeyHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := &PreferenceController{PreferenceService: nil}
	engine := gin.New()
	engine.GET("/api/v1/me/preferences", ctrl.GetMyPreferences)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me/preferences", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	var result res.Result[any]
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, xerror.InvalidRequestHeaderError.Code, result.Code) // 4604
}

// missing pubkey header -> 4604.
func TestUpdateMyPreferences_MissingPubkeyHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := &PreferenceController{PreferenceService: nil}
	engine := gin.New()
	engine.PUT("/api/v1/me/preferences", ctrl.UpdateMyPreferences)

	body, _ := json.Marshal(map[string]any{"requireApproval": true})
	req := httptest.NewRequest(http.MethodPut, "/api/v1/me/preferences", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	// Deliberately do not set the pubkey header
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	var result res.Result[any]
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
	assert.Equal(t, xerror.InvalidRequestHeaderError.Code, result.Code) // 4604
}

// requireApproval missing (empty body) -> 4601; and HTTP 200 (ShouldBind, not Bind).
func TestUpdateMyPreferences_MissingFieldReturns200(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := &PreferenceController{PreferenceService: nil}
	engine := gin.New()
	engine.PUT("/api/v1/me/preferences", ctrl.UpdateMyPreferences)

	body, _ := json.Marshal(map[string]any{}) // requireApproval missing
	req := httptest.NewRequest(http.MethodPut, "/api/v1/me/preferences", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("pubkey", "pk_caller")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	var result res.Result[any]
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
	assert.Equal(t, http.StatusOK, rec.Code)                           // uniformly HTTP 200
	assert.Equal(t, xerror.RequestParamsFormatError.Code, result.Code) // 4601
}
