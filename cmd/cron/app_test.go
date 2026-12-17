package cron

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
)

func TestProtectJob(t *testing.T) {
	var buf bytes.Buffer
	if err := log.ConfigureWriter("release", "info", "json", &buf); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { log.Configure("release", "", "") })
	buf.Reset()

	want := errors.New("job failed")
	if err := protectJob("demo", func() error { return want }); err != want {
		t.Errorf("error not passed through: %v", err)
	}

	err := protectJob("demo", func() error { panicInJob(); return nil })
	if err == nil || !strings.Contains(err.Error(), "panic in cron job demo: job exploded") {
		t.Errorf("panic not turned into an error: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "panic recovered in cron job demo") || !strings.Contains(out, "panicInJob") {
		t.Errorf("panic not logged with its stack: %s", out)
	}
}

func panicInJob() { panic("job exploded") }
