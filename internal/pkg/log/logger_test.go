package log

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

// capture configures the global logger to write into a buffer and restores the release defaults afterwards.
func capture(t *testing.T, env, level, format string) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	if err := ConfigureWriter(env, level, format, &buf); err != nil {
		t.Fatalf("configure: %v", err)
	}
	t.Cleanup(func() { _ = initLogger(releaseLevel, releaseFormat, os.Stderr) })
	return &buf
}

// lines decodes the JSON lines written so far.
func lines(t *testing.T, buf *bytes.Buffer) []map[string]interface{} {
	t.Helper()
	var out []map[string]interface{}
	sc := bufio.NewScanner(bytes.NewReader(buf.Bytes()))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var m map[string]interface{}
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			t.Fatalf("not a JSON line: %q: %v", sc.Text(), err)
		}
		out = append(out, m)
	}
	return out
}

func TestResolveSettings(t *testing.T) {
	cases := []struct {
		env, level, format    string
		wantLevel, wantFormat string
		wantProblems          int
	}{
		{"release", "", "", "info", "json", 0},
		{"debug", "", "", "debug", "console", 0},
		{"test", "", "", "debug", "console", 0},
		{"release", "DEBUG", "console", "debug", "console", 0},
		{"release", "warning", "", "warn", "json", 0},
		{"release", "verbose", "xml", "info", "json", 2},
		{"debug", "error", "JSON", "error", "json", 0},
	}
	for _, c := range cases {
		l, f, p := resolveSettings(c.env, c.level, c.format)
		if l != c.wantLevel || f != c.wantFormat || len(p) != c.wantProblems {
			t.Errorf("resolveSettings(%q,%q,%q) = %q,%q,%d problems; want %q,%q,%d",
				c.env, c.level, c.format, l, f, len(p), c.wantLevel, c.wantFormat, c.wantProblems)
		}
	}
}

func TestConfigureAppliesLevelAndJSON(t *testing.T) {
	buf := capture(t, "release", "", "")
	Debugf("hidden %d", 1)
	Infof("shown %d", 2)
	got := lines(t, buf)
	// first line: the effective configuration
	if len(got) != 2 {
		t.Fatalf("want 2 lines (configured + shown), got %d: %s", len(got), buf.String())
	}
	if !strings.Contains(got[0]["msg"].(string), "level=info format=json") {
		t.Errorf("configuration line: %v", got[0]["msg"])
	}
	if got[1]["msg"] != "shown 2" || got[1]["level"] != "info" {
		t.Errorf("unexpected line: %v", got[1])
	}
}

func TestConfigureInvalidValueWarnsAndFallsBack(t *testing.T) {
	buf := capture(t, "release", "loud", "")
	got := lines(t, buf)
	if len(got) != 2 || got[0]["level"] != "warn" || !strings.Contains(got[0]["msg"].(string), `"loud"`) {
		t.Fatalf("want a WARN about the invalid level then the configuration line, got %s", buf.String())
	}
}

func TestStackOnlyOnError(t *testing.T) {
	buf := capture(t, "release", "debug", "json")
	buf.Reset()
	WithTraceId("t1").Warnf("handled")
	Warn("handled too")
	WithTraceId("t1").Errorf("failed")
	Error("failed too")
	got := lines(t, buf)
	if len(got) != 4 {
		t.Fatalf("want 4 lines, got %d", len(got))
	}
	for i, l := range got {
		_, has := l["stacktrace"]
		if want := i >= 2; has != want {
			t.Errorf("line %d (%v): stacktrace present=%v, want %v", i, l["level"], has, want)
		}
	}
	if got[2]["trace.id"] != "t1" {
		t.Errorf("trace id missing: %v", got[2])
	}
}

func TestRecoveredLogsStack(t *testing.T) {
	buf := capture(t, "release", "", "")
	buf.Reset()
	func() {
		defer func() {
			if r := recover(); r != nil {
				Recovered(WithTraceId("t2"), "test job", r)
			}
		}()
		panicHere()
	}()
	got := lines(t, buf)
	if len(got) != 1 || got[0]["level"] != "error" {
		t.Fatalf("want one ERROR line, got %s", buf.String())
	}
	if !strings.Contains(got[0]["msg"].(string), "panic recovered in test job: boom") {
		t.Errorf("message: %v", got[0]["msg"])
	}
	if st, _ := got[0]["stacktrace"].(string); !strings.Contains(st, "panicHere") {
		t.Errorf("stack does not name the panicking function: %q", st)
	}
}

func panicHere() { panic("boom") }

func TestCallSite(t *testing.T) {
	f := CallSite(0)
	if f.Key != "site" || !strings.HasPrefix(f.String, "log/logger_test.go:") {
		t.Errorf("CallSite(0) = %s=%q", f.Key, f.String)
	}
}

func TestLimiter(t *testing.T) {
	now := time.Unix(1000, 0)
	l := NewLimiter(time.Minute)
	l.now = func() time.Time { return now }

	if ok, held := l.Allow(); !ok || held != 0 {
		t.Fatalf("first: %v %d", ok, held)
	}
	for i := 0; i < 3; i++ {
		if ok, _ := l.Allow(); ok {
			t.Fatalf("held line %d let through", i)
		}
	}
	now = now.Add(61 * time.Second)
	if ok, held := l.Allow(); !ok || held != 3 {
		t.Fatalf("after interval: %v %d, want true 3", ok, held)
	}
}

func TestLimiterWritesWarnThenDebug(t *testing.T) {
	buf := capture(t, "release", "debug", "json")
	buf.Reset()
	l := NewLimiter(time.Hour)
	l.Warnf(nil, "relay down %d", 1)
	l.Warnf(nil, "relay down %d", 2)
	l.Errorf(nil, "db down %d", 3) // same limiter: Errorf is held back as well
	got := lines(t, buf)
	if len(got) != 3 || got[0]["level"] != "warn" || got[1]["level"] != "debug" || got[2]["level"] != "debug" {
		t.Fatalf("levels: %s", buf.String())
	}

	buf.Reset()
	e := NewLimiter(time.Hour)
	e.Errorf(nil, "db down")
	if got := lines(t, buf); len(got) != 1 || got[0]["level"] != "error" {
		t.Fatalf("Errorf first line: %s", buf.String())
	}
}
