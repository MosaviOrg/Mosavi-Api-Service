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

// postPreview posts the given body to /api/v1/qrcode/preview and returns the response body code.
// QrcodeService is passed as nil: the cases below all short-circuit at handler parameter validation and never reach the service.
func postPreview(t *testing.T, body []byte) res.Result[any] {
	t.Helper()
	gin.SetMode(gin.TestMode)
	ctrl := &QrcodeController{QrcodeService: nil}
	engine := gin.New()
	engine.POST("/api/v1/qrcode/preview", ctrl.Preview)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/qrcode/preview", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	var result res.Result[any]
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
	assert.Equal(t, http.StatusOK, rec.Code) // uniformly HTTP 200
	return result
}

// scheme field missing (empty object) -> 4601.
func TestPreview_MissingScheme(t *testing.T) {
	body, _ := json.Marshal(map[string]any{})
	assert.Equal(t, xerror.RequestParamsFormatError.Code, postPreview(t, body).Code) // 4601
}

// empty scheme string -> 4601 (required fails).
func TestPreview_EmptyScheme(t *testing.T) {
	body, _ := json.Marshal(map[string]any{"scheme": ""})
	assert.Equal(t, xerror.RequestParamsFormatError.Code, postPreview(t, body).Code) // 4601
}

// scheme longer than 128 -> 4602.
func TestPreview_TooLong(t *testing.T) {
	long := make([]byte, 129)
	for i := range long {
		long[i] = 'a'
	}
	body, _ := json.Marshal(map[string]any{"scheme": string(long)})
	assert.Equal(t, xerror.RequestParamsValidateError.Code, postPreview(t, body).Code) // 4602
}

// invalid format (contains ://, a space, or an invalid first character) -> 4602.
func TestPreview_InvalidFormat(t *testing.T) {
	for _, s := range []string{"potato://channel", "pota to", "1potato", "-potato", "汉字"} {
		body, _ := json.Marshal(map[string]any{"scheme": s})
		assert.Equal(t, xerror.RequestParamsValidateError.Code, postPreview(t, body).Code, "scheme=%q should return 4602", s) // 4602
	}
}
