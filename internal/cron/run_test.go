package cron

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
)

func TestRunTick(t *testing.T) {
	var buf bytes.Buffer
	if err := log.ConfigureWriter("release", "info", "json", &buf); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { log.Configure("release", "", "") })

	buf.Reset()
	runTick("[TestCron]", "scheduled refresh", func() error {
		return errors.New("dial tcp 10.0.0.9:5432: connect: connection refused")
	})
	out := buf.String()
	if !strings.Contains(out, `"level":"error"`) || !strings.Contains(out, "[TestCron] scheduled refresh failed") || strings.Contains(out, "10.0.0.9") {
		t.Errorf("error line: %s", out)
	}

	buf.Reset()
	runTick("[TestCron]", "scheduled refresh", func() error { panicInTick(); return nil }) // must not propagate
	out = buf.String()
	if !strings.Contains(out, "panic recovered in [TestCron] scheduled refresh: tick exploded") || !strings.Contains(out, "panicInTick") {
		t.Errorf("panic line: %s", out)
	}
}

func panicInTick() { panic("tick exploded") }
