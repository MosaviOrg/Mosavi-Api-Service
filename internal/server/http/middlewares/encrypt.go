package middlewares

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"time"

	commonEncrypt "github.com/MosaviOrg/Mosavi-Go-Common/encrypt"
	"github.com/gin-gonic/gin"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/constant"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/response"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
)

// encryptFailures bounds the WARN lines of request decryption / response encryption failures: one per minute, the rest
// at DEBUG. A single bad client stays quiet; a wrong server key (every request fails) still shows up at WARN.
var encryptFailures = log.NewLimiter(time.Minute)

// shouldSkipEncrypt checks whether the request path is in the encryption skip list
func shouldSkipEncrypt(path string, skipPaths []string) bool {
	for _, sp := range skipPaths {
		if strings.HasSuffix(path, sp) {
			return true
		}
	}
	return false
}

// pathHasPrefix checks whether the request path falls under any prefix (used for whole-group decisions)
func pathHasPrefix(path string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}

// SkipGzipForEncrypt skips Gzip compression for encrypted requests
// The Gzip middleware checks the Accept-Encoding header to decide whether to compress
// This middleware runs before Gzip and removes Accept-Encoding under the same decision conditions as EncryptMiddleware
// Note: it does not create an ApiContext, to avoid generating a different TraceId from EncryptMiddleware
//
// Two path parameters (independent of the request ek, decided purely by path):
//   - skipPaths:           path suffixes that are not encrypted, keeping Accept-Encoding (gzip works normally)
//   - alwaysSkipPrefixes:  path prefixes that are unconditionally encrypted, always removing Accept-Encoding (never gzip)
//
// Why alwaysSkipPrefixes exists: these endpoints are unconditionally encrypted, and if Accept-Encoding were not stripped, gzip would
// compress the ciphertext while the Content-Encoding header is deleted by EncryptMiddleware, so the client would receive unlabeled gzip
// bytes it cannot decode. Which prefixes belong to this kind is decided by the caller through route wiring; this middleware is unaware of the encryption algorithm.
func SkipGzipForEncrypt(skipPaths []string, alwaysSkipPrefixes []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if shouldSkipEncrypt(path, skipPaths) {
			c.Next()
			return
		}
		// Unconditionally encrypted prefixes: skip gzip unconditionally
		if pathHasPrefix(path, alwaysSkipPrefixes) {
			c.Request.Header.Del("Accept-Encoding")
			c.Next()
			return
		}
		if c.GetHeader(constant.HeaderContentEK) != "" {
			c.Request.Header.Del("Accept-Encoding")
		}
		c.Next()
	}
}

// EncryptMiddleware is the encrypted transport middleware
// POST/PUT: request decryption + response encryption
// GET:      response encryption
// Decision conditions: nip44=false encrypts every request that carries x-content-ek; nip44=true is unconditional.
// The client version (User-Agent) plays no part: a request with x-content-ek is always decrypted and its response always encrypted.
// nip44=false uses hybrid (AES-CBC body + NIP-44 wrapped key); nip44=true uses whole-body pure NIP-44.
// Which one is used is specified per endpoint at the route wiring; the middleware is unaware of the specific routes.
func EncryptMiddleware(serverPrivateKey string, skipPaths []string, nip44 bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Skipped paths skip the encryption check
		if shouldSkipEncrypt(c.Request.URL.Path, skipPaths) {
			c.Next()
			return
		}

		ek := c.GetHeader(constant.HeaderContentEK)
		if !nip44 && ek == "" {
			c.Next()
			return
		}

		apiCtx := apicontext.NewApiContext(c)
		pubkey := apiCtx.Pubkey
		logger := log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId())

		// ===== Request decryption (POST / PUT methods with a body) =====
		if c.Request.Method == http.MethodPost || c.Request.Method == http.MethodPut {
			bodyBytes, err := io.ReadAll(c.Request.Body)
			if err != nil {
				logger.Debugf("[Encrypt] failed to read request body - Path: %s, Error: %v", c.Request.URL.Path, err)
				response.Error(c, xerror.DecryptRequestFailed)
				c.Abort()
				return
			}

			logger.Debugf("[Encrypt] encrypted request - Method: %s, Path: %s, CT: %d bytes",
				c.Request.Method, c.Request.URL.Path, len(bodyBytes))

			var plaintext []byte
			if nip44 {
				plaintext, err = commonEncrypt.Nip44Decrypt(string(bodyBytes), pubkey, serverPrivateKey)
			} else {
				plaintext, err = commonEncrypt.HybridDecryptAES(ek, string(bodyBytes), pubkey, serverPrivateKey)
			}
			if err != nil {
				encryptFailures.Warnf(logger, "[Encrypt] request decryption failed - Path: %s, Error: %v", c.Request.URL.Path, err)
				response.Error(c, xerror.DecryptRequestFailed)
				c.Abort()
				return
			}

			logger.Debugf("[Encrypt] decryption succeeded - Path: %s, Plaintext: %d bytes",
				c.Request.URL.Path, len(plaintext))

			c.Request.Body = io.NopCloser(bytes.NewReader(plaintext))
			c.Request.ContentLength = int64(len(plaintext))
			c.Request.Header.Set("Content-Type", "application/json")
		}

		// ===== Replace the ResponseWriter =====
		ew := &encryptResponseWriter{
			ResponseWriter: c.Writer,
			body:           &bytes.Buffer{},
			statusCode:     http.StatusOK,
		}
		c.Writer = ew

		c.Next()

		// ===== Response encryption =====
		originalBody := ew.body.Bytes()
		if len(originalBody) == 0 {
			c.Writer = ew.ResponseWriter
			c.Writer.WriteHeader(ew.statusCode)
			return
		}

		logger.Debugf("[Encrypt] plaintext before encryption - Path: %s, %d bytes", c.Request.URL.Path, len(originalBody))

		// Body encryption: only the algorithm differs by nip44, and both paths produce a unified Wire; fallback / framing / writing out are all shared
		var wire commonEncrypt.Wire
		var err error
		if nip44 {
			wire.Header.EK = ek // echo back the ek value carried by the request
			wire.Body.CT, err = commonEncrypt.Nip44Encrypt(originalBody, pubkey, serverPrivateKey)
		} else {
			wire, err = commonEncrypt.HybridEncryptAES(originalBody, pubkey, serverPrivateKey)
		}
		if err != nil {
			if nip44 {
				// A pure NIP-44 endpoint never returns plaintext: on encryption failure it returns a 500 with an empty body, without leaking the verification result
				encryptFailures.Warnf(logger, "[Encrypt] response encryption failed (no fallback to plaintext) - Path: %s, Error: %v", c.Request.URL.Path, err)
				ew.ResponseWriter.WriteHeader(http.StatusInternalServerError)
				return
			}
			encryptFailures.Warnf(logger, "[Encrypt] response encryption failed, falling back to plaintext - Path: %s, Error: %v", c.Request.URL.Path, err)
			ew.ResponseWriter.WriteHeader(ew.statusCode)
			_, _ = ew.ResponseWriter.Write(originalBody)
			return
		}

		logger.Debugf("[Encrypt] encrypted response - Path: %s, CT: %d bytes", c.Request.URL.Path, len(wire.Body.CT))

		c.Writer = ew.ResponseWriter
		c.Writer.Header().Del("Content-Encoding")
		c.Writer.Header().Del("Content-Length")
		c.Header(constant.HeaderContentEK, wire.Header.EK)
		c.Header("Content-Type", "text/plain; charset=utf-8")
		c.Writer.WriteHeader(ew.statusCode)
		_, _ = c.Writer.Write([]byte(wire.Body.CT))
	}
}

// encryptResponseWriter wraps gin.ResponseWriter and captures the handler output into a buffer
type encryptResponseWriter struct {
	gin.ResponseWriter
	body       *bytes.Buffer
	statusCode int
}

// Write intercepts: writes into the buffer instead of outputting directly
func (w *encryptResponseWriter) Write(b []byte) (int, error) {
	return w.body.Write(b)
}

// WriteString intercepts: prevents c.String() / io.WriteString from bypassing the buffer
func (w *encryptResponseWriter) WriteString(s string) (int, error) {
	return w.body.WriteString(s)
}

// WriteHeader intercepts: records the status code and does not output yet
func (w *encryptResponseWriter) WriteHeader(code int) {
	w.statusCode = code
}
