package middlewares

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	commonEncrypt "github.com/MosaviOrg/Mosavi-Go-Common/encrypt"
	"github.com/gin-gonic/gin"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/constant"
)

const (
	testServerPrivKey = "a5b1d2df64283004310a8a29e50057bb2794603bfc5df418b2183752c365ae08"
	testClientPubkey  = "d64e126f423fff503f97ba54f2b1069b6bb434507fdb542d88e0c751cdbc2bf6"
	testUserAgent     = "Version/1.8.2 Build/944 OS/ios OSVersion/26.3.1 Device/iPhone13,2 Resolution/1170*2532 Env/187 Language/zh-Hans AppName/MosaviTest BuildConfig/testFlight TimeZoneID/Asia/Tokyo TimeZone/UTC+09:00"
	// Pre-generated real encrypted data, the plaintext is: {"name":"realdata","value":999,"nested":{"key":"val"}}
	testRealEK = "AlUz+oREu0aP4/JYX9a2euP7HNblE3I4EFA4P3xWWf1q38bxP87yGjhLebVmzKIlvbdqJgx8Uas+3b0+zJXGorA4ND9KuCuol7gChBWpxVNKowJcIW1y47qn+jdSyNkHn+Q0"
	testRealCT = "X1JhLAmJmMVQXQ8qQKhA87jIseD9wqPufAOjsRPxzuuWxjFIdC3L9ew+thdzSVjnKdv3+Dbd4n3uPgLEgcCp9w=="
)

// setupRouter builds a test Gin Engine with EncryptMiddleware
func setupRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(EncryptMiddleware(testServerPrivKey, nil, false))

	// Mock handler: echo the request body
	r.POST("/test", func(c *gin.Context) {
		var body map[string]any
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusOK, gin.H{"code": 6402, "msg": err.Error(), "data": gin.H{}})
			return
		}
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "success", "data": body})
	})

	// Mock handler: required-field validation (triggers an error response)
	type strictBody struct {
		Name string `json:"name" binding:"required"`
	}
	r.POST("/test-strict", func(c *gin.Context) {
		var body strictBody
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusOK, gin.H{"code": 6402, "msg": err.Error(), "data": gin.H{}})
			return
		}
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "success", "data": body})
	})

	// Mock GET handler
	r.GET("/test", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "success", "data": gin.H{"items": []string{"a", "b"}, "total": 2}})
	})

	return r
}

// decryptResponse decrypts the response body
func decryptResponse(t *testing.T, w *httptest.ResponseRecorder) []byte {
	t.Helper()
	respEK := w.Header().Get(constant.HeaderContentEK)
	if respEK == "" {
		t.Fatalf("response is missing the x-content-ek header, body: %s", w.Body.String())
	}
	plaintext, err := commonEncrypt.HybridDecryptAES(respEK, w.Body.String(), testClientPubkey, testServerPrivKey)
	if err != nil {
		t.Fatalf("response decryption failed: %v", err)
	}
	return plaintext
}

// TestEncryptMiddleware_POST_Decrypt verifies POST request decryption + response encryption
func TestEncryptMiddleware_POST_Decrypt(t *testing.T) {
	r := setupRouter()

	// Build the encrypted request
	plainJSON := `{"name":"test","value":123}`
	wire, err := commonEncrypt.HybridEncryptAES([]byte(plainJSON), testClientPubkey, testServerPrivKey)
	if err != nil {
		t.Fatalf("failed to encrypt the request body: %v", err)
	}

	req := httptest.NewRequest("POST", "/test", bytes.NewBufferString(wire.Body.CT))
	req.Header.Set(constant.HeaderPubkey, testClientPubkey)
	req.Header.Set(constant.HeaderContentEK, wire.Header.EK)
	req.Header.Set("User-Agent", testUserAgent)
	req.Header.Set("Content-Type", "text/plain")

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	// Decrypt the response
	plaintext := decryptResponse(t, w)
	t.Logf("POST decrypted response: %s", string(plaintext))

	var resp map[string]any
	if err := json.Unmarshal(plaintext, &resp); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}
	if resp["code"].(float64) != 0 {
		t.Fatalf("expected code=0, got: %v, msg: %v", resp["code"], resp["msg"])
	}

	data := resp["data"].(map[string]any)
	if data["name"] != "test" || data["value"].(float64) != 123 {
		t.Errorf("decrypted data does not match: %+v", data)
	}
}

// TestEncryptMiddleware_GET_Encrypt verifies GET request response encryption
func TestEncryptMiddleware_GET_Encrypt(t *testing.T) {
	r := setupRouter()

	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set(constant.HeaderPubkey, testClientPubkey)
	req.Header.Set(constant.HeaderContentEK, "dummy-ek-for-get")
	req.Header.Set("User-Agent", testUserAgent)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	plaintext := decryptResponse(t, w)
	t.Logf("GET decrypted response: %s", string(plaintext))

	if !bytes.Contains(plaintext, []byte(`"total"`)) {
		t.Error("the decrypted GET response does not contain total")
	}
}

// TestEncryptMiddleware_SDK_Nip44 verifies that the North America SDK path /catalog/resolve sends and receives with pure NIP-44
func TestEncryptMiddleware_SDK_Nip44(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(EncryptMiddleware(testServerPrivKey, nil, true))
	r.POST("/api/v1/catalog/resolve", func(c *gin.Context) {
		var body map[string]any
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusOK, gin.H{"code": 6402, "msg": err.Error(), "data": gin.H{}})
			return
		}
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "success", "data": body})
	})

	// The client body uses NIP-44 (the session key is symmetric; the test uses Nip44Encrypt to simulate the client)
	plainJSON := `{"package_name":"com.example","cert_sha256":"abcd"}`
	reqCT, err := commonEncrypt.Nip44Encrypt([]byte(plainJSON), testClientPubkey, testServerPrivKey)
	if err != nil {
		t.Fatalf("NIP-44 request encryption failed: %v", err)
	}

	req := httptest.NewRequest("POST", "/api/v1/catalog/resolve", bytes.NewBufferString(reqCT))
	req.Header.Set(constant.HeaderPubkey, testClientPubkey)
	req.Header.Set("Content-Type", "text/plain")

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	// A pure NIP-44 endpoint does not set the ek header
	if got := w.Header().Get(constant.HeaderContentEK); got != "" {
		t.Fatalf("the response of a pure NIP-44 endpoint should not carry the ek header, got: %s", got)
	}
	respPlain, err := commonEncrypt.Nip44Decrypt(w.Body.String(), testClientPubkey, testServerPrivKey)
	if err != nil {
		t.Fatalf("NIP-44 response decryption failed: %v, body=%s", err, w.Body.String())
	}
	t.Logf("North America SDK decrypted response: %s", string(respPlain))

	var resp map[string]any
	if err := json.Unmarshal(respPlain, &resp); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}
	if resp["code"].(float64) != 0 {
		t.Fatalf("expected code=0, got: %v, msg: %v", resp["code"], resp["msg"])
	}
	data := resp["data"].(map[string]any)
	if data["package_name"] != "com.example" || data["cert_sha256"] != "abcd" {
		t.Errorf("decrypted data does not match: %+v", data)
	}
}

// TestEncryptMiddleware_NoEK_PlainResponse verifies that a request without x-content-ek is not encrypted
func TestEncryptMiddleware_NoEK_PlainResponse(t *testing.T) {
	r := setupRouter()

	body := `{"name":"plain","value":1}`
	req := httptest.NewRequest("POST", "/test", bytes.NewBufferString(body))
	req.Header.Set(constant.HeaderPubkey, testClientPubkey)
	req.Header.Set("User-Agent", testUserAgent)
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Header().Get(constant.HeaderContentEK) != "" {
		t.Error("without ek the response should not have the x-content-ek header")
	}
	respBody := w.Body.String()
	if respBody[0] != '{' {
		t.Errorf("the response should be plaintext JSON, got: %s...", respBody[:min(50, len(respBody))])
	}
	t.Logf("plaintext response: %s", respBody)
}

// testAnyVersionUAs are User-Agent values with current, old, missing and malformed versions. Encryption does not depend
// on the client version: every one of them gets the same treatment.
var testAnyVersionUAs = []string{
	testUserAgent,
	"Version/1.8.1 Build/900 OS/ios OSVersion/18.0 Device/iPhone13,2",
	"Version/1.0.0 Build/18 OS/android",
	"Version/abc OS/ios",
	"OS/ios Device/iPhone13,2",
	"",
}

// TestEncryptMiddleware_AnyVersion_RoundTrip verifies that a request with x-content-ek is decrypted and its response
// encrypted whatever version the User-Agent claims.
func TestEncryptMiddleware_AnyVersion_RoundTrip(t *testing.T) {
	r := setupRouter()
	for _, ua := range testAnyVersionUAs {
		wire, err := commonEncrypt.HybridEncryptAES([]byte(`{"name":"any-version","value":7}`), testClientPubkey, testServerPrivKey)
		if err != nil {
			t.Fatalf("failed to encrypt the request body: %v", err)
		}
		req := httptest.NewRequest("POST", "/test", bytes.NewBufferString(wire.Body.CT))
		req.Header.Set(constant.HeaderPubkey, testClientPubkey)
		req.Header.Set(constant.HeaderContentEK, wire.Header.EK)
		if ua != "" {
			req.Header.Set("User-Agent", ua)
		}
		req.Header.Set("Content-Type", "text/plain")

		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		var resp map[string]any
		if err := json.Unmarshal(decryptResponse(t, w), &resp); err != nil {
			t.Fatalf("ua=%q: json.Unmarshal failed: %v", ua, err)
		}
		if resp["code"].(float64) != 0 {
			t.Fatalf("ua=%q: expected code=0, got: %v, msg: %v", ua, resp["code"], resp["msg"])
		}
		if data := resp["data"].(map[string]any); data["name"] != "any-version" {
			t.Errorf("ua=%q: decrypted data does not match: %+v", ua, data)
		}
	}
}

// TestEncryptMiddleware_AnyVersion_PlaintextBodyRejected verifies that a client cannot skip encryption by claiming an
// old, missing or malformed version: a request with x-content-ek whose body is not ciphertext is rejected with 6409
// and never reaches the handler as plaintext.
func TestEncryptMiddleware_AnyVersion_PlaintextBodyRejected(t *testing.T) {
	r := setupRouter()
	for _, ua := range testAnyVersionUAs {
		req := httptest.NewRequest("POST", "/test", bytes.NewBufferString(`{"name":"plain","value":2}`))
		req.Header.Set(constant.HeaderPubkey, testClientPubkey)
		req.Header.Set(constant.HeaderContentEK, "some-ek")
		if ua != "" {
			req.Header.Set("User-Agent", ua)
		}
		req.Header.Set("Content-Type", "application/json")

		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		var resp map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("ua=%q: json.Unmarshal failed: %v, body: %s", ua, err, w.Body.String())
		}
		if resp["code"] != float64(6409) {
			t.Errorf("ua=%q: expected code=6409, got: %v", ua, resp)
		}
	}
}

// TestEncryptMiddleware_DecryptFailure verifies that a decryption failure returns an error
func TestEncryptMiddleware_DecryptFailure(t *testing.T) {
	r := setupRouter()

	req := httptest.NewRequest("POST", "/test", bytes.NewBufferString("invalid-ct"))
	req.Header.Set(constant.HeaderPubkey, testClientPubkey)
	req.Header.Set(constant.HeaderContentEK, "invalid-ek")
	req.Header.Set("User-Agent", testUserAgent)
	req.Header.Set("Content-Type", "text/plain")

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	respEK := w.Header().Get(constant.HeaderContentEK)
	if respEK != "" {
		t.Error("the response should not have x-content-ek when decryption fails")
	}

	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}
	if resp["code"].(float64) != 6409 {
		t.Errorf("expected code=6409, got: %v", resp["code"])
	}
	t.Logf("decryption failure response (plaintext): %s", w.Body.String())
}

// TestEncryptMiddleware_POST_RealData verifies with pre-generated real encrypted data
func TestEncryptMiddleware_POST_RealData(t *testing.T) {
	r := setupRouter()

	req := httptest.NewRequest("POST", "/test", bytes.NewBufferString(testRealCT))
	req.Header.Set(constant.HeaderPubkey, testClientPubkey)
	req.Header.Set(constant.HeaderContentEK, testRealEK)
	req.Header.Set("User-Agent", testUserAgent)
	req.Header.Set("Content-Type", "text/plain")

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	plaintext := decryptResponse(t, w)
	t.Logf("real data decrypted response: %s", string(plaintext))

	if !bytes.Contains(plaintext, []byte(`"code":0`)) {
		t.Error("the response does not contain code:0")
	}
}

// TestEncryptMiddleware_ErrorResponse_Encrypted verifies that error responses are encrypted too
func TestEncryptMiddleware_ErrorResponse_Encrypted(t *testing.T) {
	r := setupRouter()

	// Send an encrypted request to /test-strict with the required field name missing -> the handler returns a 6402 error
	plainJSON := `{"invalid": true}`
	wire, err := commonEncrypt.HybridEncryptAES([]byte(plainJSON), testClientPubkey, testServerPrivKey)
	if err != nil {
		t.Fatalf("failed to encrypt the request body: %v", err)
	}

	req := httptest.NewRequest("POST", "/test-strict", bytes.NewBufferString(wire.Body.CT))
	req.Header.Set(constant.HeaderPubkey, testClientPubkey)
	req.Header.Set(constant.HeaderContentEK, wire.Header.EK)
	req.Header.Set("User-Agent", testUserAgent)
	req.Header.Set("Content-Type", "text/plain")

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	// The error response should be encrypted too
	plaintext := decryptResponse(t, w)
	t.Logf("error response decrypted: %s", string(plaintext))

	var resp map[string]any
	if err := json.Unmarshal(plaintext, &resp); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}
	if resp["code"].(float64) != 6402 {
		t.Errorf("expected code=6402, got: %v", resp["code"])
	}
}

// TestEncryptMiddleware_SkipPath_Plaintext verifies that paths in skipPaths skip encryption
func TestEncryptMiddleware_SkipPath_Plaintext(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(EncryptMiddleware(testServerPrivKey, []string{"/skip-me"}, false))
	r.GET("/skip-me", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "plain"})
	})

	req := httptest.NewRequest("GET", "/skip-me", nil)
	req.Header.Set(constant.HeaderPubkey, testClientPubkey)
	req.Header.Set(constant.HeaderContentEK, "some-ek")
	req.Header.Set("User-Agent", testUserAgent)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got: %d", w.Code)
	}
	// The response should be plaintext JSON, not encrypted text
	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("the response should be plaintext JSON, parsing failed: %v, body: %s", err, w.Body.String())
	}
	if resp["code"].(float64) != 0 {
		t.Errorf("expected code=0, got: %v", resp["code"])
	}
}

// TestSkipGzipForEncrypt_Nip44Path_StripsAcceptEncoding verifies that pure NIP-44 endpoints (/api/v1/catalog)
// remove Accept-Encoding unconditionally, even without x-content-ek:
// these endpoints are encrypted unconditionally by EncryptMiddleware(nip44=true), and if Accept-Encoding were not stripped,
// gzip would compress the ciphertext while Content-Encoding is deleted, and the client would get unlabeled gzip bytes it cannot decode.
func TestSkipGzipForEncrypt_Nip44Path_StripsAcceptEncoding(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(SkipGzipForEncrypt([]string{"/api/v1/group/bot"}, []string{"/api/v1/catalog/"}))
	r.POST("/api/v1/catalog/resolve", func(c *gin.Context) {
		// Assert after the middleware runs: the request-side Accept-Encoding has been stripped
		if got := c.Request.Header.Get("Accept-Encoding"); got != "" {
			t.Errorf("the catalog endpoint should strip Accept-Encoding, but it is still: %q", got)
		}
		c.JSON(http.StatusOK, gin.H{"code": 0})
	})

	// No x-content-ek and no version number (the calling form of the North America SDK)
	req := httptest.NewRequest("POST", "/api/v1/catalog/resolve", nil)
	req.Header.Set("Accept-Encoding", "gzip")

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got: %d", w.Code)
	}
}

// TestSkipGzipForEncrypt_NonEncryptPath_KeepsAcceptEncoding verifies that non-encrypted paths
// (the encryption skip list + ordinary paths without ek) keep Accept-Encoding, and gzip works normally.
func TestSkipGzipForEncrypt_NonEncryptPath_KeepsAcceptEncoding(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cases := []struct {
		name string
		path string
	}{
		{"encryption skip list", "/api/v1/group/bot"},
		{"ordinary path without ek", "/api/v1/user/profile"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			r.Use(SkipGzipForEncrypt([]string{"/api/v1/group/bot"}, []string{"/api/v1/catalog/"}))
			r.POST(tc.path, func(c *gin.Context) {
				if got := c.Request.Header.Get("Accept-Encoding"); got != "gzip" {
					t.Errorf("a non-encrypted path should keep Accept-Encoding=gzip, but it is: %q", got)
				}
				c.JSON(http.StatusOK, gin.H{"code": 0})
			})

			req := httptest.NewRequest("POST", tc.path, nil)
			req.Header.Set("Accept-Encoding", "gzip")

			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if w.Code != http.StatusOK {
				t.Fatalf("expected 200, got: %d", w.Code)
			}
		})
	}
}

// TestSkipGzipForEncrypt_EKStripsAcceptEncodingForAnyVersion verifies that every request with x-content-ek gets its
// Accept-Encoding stripped, whatever version the User-Agent claims, so encrypted responses are never gzip-compressed.
func TestSkipGzipForEncrypt_EKStripsAcceptEncodingForAnyVersion(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, ua := range testAnyVersionUAs {
		r := gin.New()
		r.Use(SkipGzipForEncrypt([]string{"/api/v1/group/bot"}, []string{"/api/v1/catalog/"}))
		r.POST("/api/v1/user/profile", func(c *gin.Context) {
			if got := c.Request.Header.Get("Accept-Encoding"); got != "" {
				t.Errorf("ua=%q: a request with x-content-ek should have Accept-Encoding stripped, but it is still: %q", ua, got)
			}
			c.JSON(http.StatusOK, gin.H{"code": 0})
		})

		req := httptest.NewRequest("POST", "/api/v1/user/profile", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		req.Header.Set(constant.HeaderContentEK, "some-ek")
		if ua != "" {
			req.Header.Set("User-Agent", ua)
		}

		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("ua=%q: expected 200, got: %d", ua, w.Code)
		}
	}
}
