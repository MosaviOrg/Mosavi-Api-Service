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

// missing pubkey header -> 4604 (returned before reaching the service).
// The missing-header branch does not depend on the service, so passing nil as the service is enough.
func TestUpdateMyProfile_MissingPubkeyHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := &UserProfileController{UserProfileService: nil}

	engine := gin.New()
	engine.PUT("/api/v1/me/profile", ctrl.UpdateMyProfile)

	body, _ := json.Marshal(map[string]any{"metadata": map[string]any{"kind": 0}})
	httpReq := httptest.NewRequest(http.MethodPut, "/api/v1/me/profile", bytes.NewBuffer(body))
	httpReq.Header.Set("Content-Type", "application/json")
	// Deliberately do not set the pubkey header
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httpReq)

	var result res.Result[any]
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
	assert.Equal(t, xerror.InvalidRequestHeaderError.Code, result.Code)
}

// Regression: invalid body (with header) -> HTTP 200 + body code 4601 (must not be HTTP 400).
// Verifies that BodyParse uses ShouldBind rather than Bind, in line with the "errors are uniformly HTTP 200" convention.
func TestUpdateMyProfile_MalformedBodyReturns200(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := &UserProfileController{UserProfileService: nil}

	engine := gin.New()
	engine.PUT("/api/v1/me/profile", ctrl.UpdateMyProfile)

	httpReq := httptest.NewRequest(http.MethodPut, "/api/v1/me/profile",
		bytes.NewBufferString(`{"metadata": broken`)) // invalid JSON
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("pubkey", "aaaa")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httpReq)

	assert.Equal(t, http.StatusOK, rec.Code, "error responses should be HTTP 200")

	var result res.Result[any]
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
	assert.Equal(t, xerror.RequestParamsFormatError.Code, result.Code)
}
