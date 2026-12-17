package slack

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
)

// A failed post keeps its existing return value (nil) but is now logged once, without the webhook path.
func TestReportByUrlFailureIsLogged(t *testing.T) {
	var buf bytes.Buffer
	if err := log.ConfigureWriter("release", "info", "json", &buf); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { log.Configure("release", "", "") })
	buf.Reset()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	if err := ReportByUrl("hello", config.Env{}, srv.URL+"/services/T0/B0/SECRETTOKEN"); err != nil {
		t.Fatalf("return value changed: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, `"level":"error"`) || !strings.Contains(out, "send to slack failed") || strings.Contains(out, "SECRETTOKEN") {
		t.Errorf("log: %s", out)
	}
}
