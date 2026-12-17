package infra

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
	"gorm.io/gorm/utils"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
)

const (
	// gormSlowThreshold is the duration above which a statement is logged as slow.
	gormSlowThreshold = 200 * time.Millisecond
	// gormMaxSQL is the number of SQL characters written to a log line.
	gormMaxSQL = 300
)

// gormStatementFailures bounds the WARN lines of failed / slow statements (one per minute, the rest at DEBUG): the
// caller handles the error and logs it once; these lines add the SQL and must not flood during an outage.
var gormStatementFailures = log.NewLimiter(time.Minute)

// gormLogger writes GORM's messages through the repository logger (JSON in release, trace-free) instead of GORM's
// default std-log writer with ANSI colours. Statements are logged with placeholders only (ParamsFilter drops the bound
// values, which are user data); the error text goes through log.SafeErr. gorm.ErrRecordNotFound and a cancelled
// request are not logged.
type gormLogger struct {
	level gormlogger.LogLevel
	slow  time.Duration
}

func newGormLogger() gormLogger {
	return gormLogger{level: gormlogger.Warn, slow: gormSlowThreshold}
}

func (l gormLogger) LogMode(level gormlogger.LogLevel) gormlogger.Interface {
	l.level = level
	return l
}

func (l gormLogger) Info(_ context.Context, msg string, data ...interface{}) {
	if l.level >= gormlogger.Info {
		log.Debugf("gorm: "+msg, data...)
	}
}

func (l gormLogger) Warn(_ context.Context, msg string, data ...interface{}) {
	if l.level >= gormlogger.Warn {
		log.Warnf("gorm: "+msg, data...)
	}
}

func (l gormLogger) Error(_ context.Context, msg string, data ...interface{}) {
	if l.level >= gormlogger.Error {
		log.Errorf("gorm: "+msg, data...)
	}
}

func (l gormLogger) Trace(_ context.Context, begin time.Time, fc func() (sql string, rowsAffected int64), err error) {
	if l.level <= gormlogger.Silent {
		return
	}
	elapsed := time.Since(begin)
	switch {
	case err != nil && l.level >= gormlogger.Error &&
		!errors.Is(err, gorm.ErrRecordNotFound) && !errors.Is(err, context.Canceled):
		sql, rows := fc()
		gormStatementFailures.Warnf(nil, "gorm: statement failed at %s after %s (rows %d): %s; sql: %s",
			utils.FileWithLineNum(), elapsed, rows, log.SafeErr(err), truncateSQL(sql))
	case l.slow > 0 && elapsed > l.slow && l.level >= gormlogger.Warn:
		sql, rows := fc()
		gormStatementFailures.Warnf(nil, "gorm: slow statement at %s: %s over %s (rows %d); sql: %s",
			utils.FileWithLineNum(), elapsed, l.slow, rows, truncateSQL(sql))
	}
}

// ParamsFilter keeps the bound values out of the SQL that Trace receives.
func (l gormLogger) ParamsFilter(_ context.Context, sql string, _ ...interface{}) (string, []interface{}) {
	return sql, nil
}

func truncateSQL(sql string) string {
	if len(sql) <= gormMaxSQL {
		return sql
	}
	return sql[:gormMaxSQL] + "..."
}
