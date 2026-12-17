package response

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
)

func TestLogLevelOf(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want LogLevel
	}{
		{"validation", xerror.RequestParamsValidateError, LevelDebug},
		{"runtime validation error", xerror.New("field X is required", xerror.RequestParamsValidateError.Code), LevelDebug},
		{"missing header", xerror.InvalidRequestHeaderError, LevelDebug},
		{"not found", xerror.EphemeralConfigNotFound, LevelDebug},
		{"not found wrapped with a reason", xerror.WithCause(xerror.EphemeralConfigNotFound, errors.New("not a member")), LevelDebug},
		{"forbidden", xerror.GroupQueryForbidden, LevelInfo},
		{"rate limited", xerror.JoinGroupRateLimitError, LevelInfo},
		{"business refusal", xerror.DeactivateWalletFirst, LevelInfo},
		{"signature", xerror.JoinGroupSigVerifyError, LevelSuspicious},
		{"code -15 server side", xerror.JoinGroupGetKeyError, LevelError},
		{"code 4703 server side", xerror.QuerySessionKeysFailure, LevelError},
		{"code 4703 client side", xerror.NoSessionKeysFound, LevelDebug},
		{"db failure", xerror.WithCause(xerror.UserProfileUpsertFailure, errors.New("db down")), LevelError},
		{"internal", xerror.InternalServerError, LevelError},
		{"uncoded", errors.New("boom"), LevelError},
		{"wrapped uncoded", fmt.Errorf("query: %w", errors.New("boom")), LevelError},
		{"cancelled", fmt.Errorf("query: %w", context.Canceled), LevelDebug},
		{"shared code rated as suspicious", xerror.WithClass(xerror.DeleteUserFailed, xerror.ClassSuspicious, errors.New("bad sig")), LevelSuspicious},
		{"shared code rated as client", xerror.WithClass(xerror.DeleteUserFailed, xerror.ClassClient, nil), LevelDebug},
		{"shared code rated as refusal", xerror.WithClass(xerror.DeleteUserFailed, xerror.ClassRefused, nil), LevelInfo},
		{"shared code server side", xerror.WithCause(xerror.DeleteUserFailed, errors.New("relay down")), LevelError},
	}
	for _, c := range cases {
		if got := LogLevelOf(c.err); got != c.want {
			t.Errorf("%s: LogLevelOf = %d, want %d", c.name, got, c.want)
		}
	}
}

func readLines(t *testing.T, buf *bytes.Buffer) []map[string]interface{} {
	t.Helper()
	var out []map[string]interface{}
	sc := bufio.NewScanner(bytes.NewReader(buf.Bytes()))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var m map[string]interface{}
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			t.Fatalf("not JSON: %q", sc.Text())
		}
		out = append(out, m)
	}
	return out
}

func TestLogError(t *testing.T) {
	var buf bytes.Buffer
	if err := log.ConfigureWriter("release", "debug", "json", &buf); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { log.Configure("release", "", "") })
	buf.Reset()

	l := log.WithTraceIds("trace-1", "root-1")
	LogError(l, xerror.InvalidRequestHeaderError, "op %s", "a")
	LogError(l, xerror.FeedbackIsLimited, "op b")
	dbErr := errors.New(`dial tcp 10.9.8.7:5432: connect: connection refused for user=admin`)
	LogError(l, xerror.WithCause(xerror.FeedbackSaveFailure, fmt.Errorf("insert: %w", dbErr)), "op c")
	LogError(l, nil, "nothing")

	got := readLines(t, &buf)
	if len(got) != 3 {
		t.Fatalf("want 3 lines, got %d: %s", len(got), buf.String())
	}
	wantLevels := []string{"debug", "info", "error"}
	for i, w := range wantLevels {
		if got[i]["level"] != w {
			t.Errorf("line %d level %v, want %s", i, got[i]["level"], w)
		}
		if got[i]["trace.id"] != "trace-1" {
			t.Errorf("line %d without trace id", i)
		}
		if site, _ := got[i]["site"].(string); !strings.HasPrefix(site, "response/log_test.go:") {
			t.Errorf("line %d site %q", i, site)
		}
	}
	msg := got[2]["msg"].(string)
	if !strings.Contains(msg, "op c: code: 4801") || !strings.Contains(msg, "cause: insert:") {
		t.Errorf("server error line: %q", msg)
	}
	if strings.Contains(msg, "10.9.8.7") || strings.Contains(msg, "admin") {
		t.Errorf("cause not sanitised: %q", msg)
	}
	if _, ok := got[2]["stacktrace"]; !ok {
		t.Error("ERROR line without stack")
	}
}
