package infra

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
)

func TestGormLogger(t *testing.T) {
	var buf bytes.Buffer
	if err := log.ConfigureWriter("release", "info", "json", &buf); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { log.Configure("release", "", "") })

	l := newGormLogger()
	sqlText := func() (string, int64) { return `SELECT * FROM "group_members" WHERE member_pubkey = $1`, 0 }
	ctx := context.Background()

	// not logged: success, not found, cancelled
	buf.Reset()
	l.Trace(ctx, time.Now(), sqlText, nil)
	l.Trace(ctx, time.Now(), sqlText, gorm.ErrRecordNotFound)
	l.Trace(ctx, time.Now(), sqlText, context.Canceled)
	if buf.Len() != 0 {
		t.Fatalf("unexpected lines: %s", buf.String())
	}

	// a failed statement: WARN with placeholders and a sanitised error
	gormStatementFailures = log.NewLimiter(time.Minute)
	l.Trace(ctx, time.Now(), sqlText, errors.New("dial tcp 10.2.3.4:5432: connect: connection refused"))
	out := buf.String()
	if !strings.Contains(out, `"level":"warn"`) || !strings.Contains(out, "member_pubkey = $1") || strings.Contains(out, "10.2.3.4") {
		t.Errorf("failed statement line: %s", out)
	}

	// a slow statement
	buf.Reset()
	gormStatementFailures = log.NewLimiter(time.Minute)
	l.Trace(ctx, time.Now().Add(-time.Second), sqlText, nil)
	if !strings.Contains(buf.String(), "slow statement") {
		t.Errorf("slow statement line: %s", buf.String())
	}

	// silent mode
	buf.Reset()
	l.LogMode(gormlogger.Silent).Trace(ctx, time.Now().Add(-time.Second), sqlText, errors.New("x"))
	if buf.Len() != 0 {
		t.Errorf("silent mode wrote: %s", buf.String())
	}

	// bound values never reach Trace
	if _, vars := l.ParamsFilter(ctx, "SELECT $1", "secret-value"); vars != nil {
		t.Errorf("ParamsFilter kept the values: %v", vars)
	}
}
