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

func newApkVerifyTestEngine() *gin.Engine {
	gin.SetMode(gin.TestMode)
	ctrl := &ApkVerifyController{ApkVerifyService: nil}
	engine := gin.New()
	engine.POST("/api/v1/lease/lookup", ctrl.Verify)
	return engine
}

// postLookup sends the request and asserts the HTTP status is always 200 (convention: errors are uniformly HTTP 200 + body code).
func postLookup(t *testing.T, body string) res.Result[any] {
	t.Helper()
	engine := newApkVerifyTestEngine()
	httpReq := httptest.NewRequest(http.MethodPost, "/api/v1/lease/lookup",
		bytes.NewBufferString(body))
	httpReq.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httpReq)
	assert.Equal(t, http.StatusOK, rec.Code, "error responses should be HTTP 200, never 400")
	var result res.Result[any]
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
	return result
}

// Regression: invalid parameter format -> HTTP 200 + body code 4601 (must not be HTTP 400).
// BodyParse uses ShouldBind, and a binding failure returns before reaching the service.
func TestVerify_ParamsFormatErrorReturns200(t *testing.T) {
	validCert := string(bytes.Repeat([]byte("ab"), 32)) // valid 64-character hex
	cases := map[string]string{
		"cert_sha256 not hex":                             `{"package_name":"com.example.app","cert_sha256":"` + string(bytes.Repeat([]byte("zz"), 32)) + `"}`,
		"cert_sha256 too short":                           `{"package_name":"com.example.app","cert_sha256":"abcd"}`,
		"cert_sha256 too long":                            `{"package_name":"com.example.app","cert_sha256":"` + validCert + `ab"}`,
		"cert_sha256 missing":                             `{"package_name":"com.example.app"}`,
		"package_name missing":                            `{"cert_sha256":"` + validCert + `"}`,
		"package_name type mismatch":                      `{"package_name":123,"cert_sha256":"` + validCert + `"}`,
		"hash not hex":                                    `{"package_name":"com.example.app","cert_sha256":"` + validCert + `","hash":"` + string(bytes.Repeat([]byte("zz"), 32)) + `"}`,
		"hash wrong length":                               `{"package_name":"com.example.app","cert_sha256":"` + validCert + `","hash":"abcd"}`,
		"empty body object (all required fields missing)": `{}`,
		"body is invalid JSON":                            `{"package_name": broken`,
	}
	for desc, body := range cases {
		t.Run(desc, func(t *testing.T) {
			result := postLookup(t, body)
			assert.Equal(t, xerror.RequestParamsFormatError.Code, result.Code, desc) // 4601
		})
	}
}
