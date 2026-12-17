package http

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
)

func TestRecoverPanicLogsStackAndKeepsServing(t *testing.T) {
	var buf bytes.Buffer
	if err := log.ConfigureWriter("release", "info", "json", &buf); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { log.Configure("release", "", "") })
	buf.Reset()

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(gin.CustomRecoveryWithWriter(nil, recoverPanic))
	engine.GET("/boom/:id", func(c *gin.Context) { panicInHandler() })
	engine.GET("/ok", func(c *gin.Context) { c.String(http.StatusOK, "ok") })

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/boom/123", nil)
	req.Header.Set("Trace-Id", "trace-panic")
	engine.ServeHTTP(w, req)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status %d, want 500", w.Code)
	}
	out := buf.String()
	for _, want := range []string{`"level":"error"`, "panic recovered in HTTP handler GET /boom/:id: handler exploded", "panicInHandler", `"trace.id":"trace-panic"`} {
		if !strings.Contains(out, want) {
			t.Errorf("log line misses %q: %s", want, out)
		}
	}

	w = httptest.NewRecorder()
	engine.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/ok", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("engine stopped serving after a panic: %d", w.Code)
	}
}

func panicInHandler() { panic("handler exploded") }
