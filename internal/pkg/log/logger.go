// Package log is the Mosavi-Api-Service logging adaptation layer.
//
// Business code accesses the go-common log package through this package; this file is a thin wrapper that forwards to
// github.com/MosaviOrg/Mosavi-Go-Common/log and keeps this repository's API shape
// (the same pattern as internal/pkg/apicontext). When go-common is upgraded or its implementation replaced later, only this file needs to change.
//
// The trace fields use transitional dual writing: the existing trace.id / span.id are kept as is (the consumers are unknown, and framework
// consolidation should not change existing behaviour), and the upstream standard root.trace.id is added at the same time. Both old and new searches hit;
// once it is confirmed that no consumer depends on span.id, that field can be removed to converge on the upstream naming.
package log

import (
	"context"
	"io"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"

	commonlog "github.com/MosaviOrg/Mosavi-Go-Common/log"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/constant"
)

// Field is an alias of the go-common log field type (i.e. zap.Field), used together with WithFields.
type Field = commonlog.Field

// Field factories (forwarded to go-common so callers need no direct dependency on zap)
var (
	String   = commonlog.String
	Int      = commonlog.Int
	Int64    = commonlog.Int64
	Float64  = commonlog.Float64
	Bool     = commonlog.Bool
	Duration = commonlog.Duration
	Time     = commonlog.Time
	Any      = commonlog.Any
	ErrField = commonlog.ErrorField
)

// timeLayout is the human-readable time format, uniform across both environments (the original implementation used this layout only in non-release).
const timeLayout = "2006-01-02 15:04:05.000"

// Defaults of the release environment and of the other environments (debug / test), used when the configuration leaves
// Basic.LogLevel / Basic.LogFormat empty.
const (
	releaseLevel  = "info"
	releaseFormat = "json"
	devLevel      = "debug"
	devFormat     = "console"
)

// init installs the release defaults (info, json) so that lines written before the configuration has been read
// (configuration errors) are already structured. Configure replaces them once the configuration is known.
func init() {
	if err := initLogger(releaseLevel, releaseFormat, os.Stderr); err != nil {
		panic(err)
	}
}

// initLogger (re)initializes the go-common global logger.
// callerSkip is 2 - upstream's default of 1 is for callers that call go-common directly, and this package adds one forwarding layer,
// without +1 the log caller would point at this file rather than the real business call site.
func initLogger(level, format string, out io.Writer) error {
	return commonlog.Init(
		commonlog.WithLevelString(level),
		commonlog.WithFormat(format),
		commonlog.WithTimeFormat(timeLayout),
		commonlog.WithCallerSkip(2),
		commonlog.WithOutput(out),
	)
}

// Configure applies the log level and format of the configuration; config.NewEnv calls it right after the configuration
// has been decoded, before any other component starts.
//
// env is Basic.Env, level is Basic.LogLevel (debug / info / warn / error), format is Basic.LogFormat (json / console).
// An empty level or format takes the default of the environment: info + json for release, debug + console otherwise.
// An unknown value is reported with a WARN line and replaced by that default. The effective settings are logged once at INFO.
func Configure(env, level, format string) {
	if err := configure(env, level, format, os.Stderr); err != nil {
		panic(err)
	}
}

// ConfigureWriter is Configure with the output written to out instead of stderr (tests, tools).
func ConfigureWriter(env, level, format string, out io.Writer) error {
	return configure(env, level, format, out)
}

func configure(env, level, format string, out io.Writer) error {
	effLevel, effFormat, problems := resolveSettings(env, level, format)
	if err := initLogger(effLevel, effFormat, out); err != nil {
		return err
	}
	for _, p := range problems {
		Warnf("invalid logging configuration: %s", p)
	}
	Infof("logger configured: env=%q level=%s format=%s", env, effLevel, effFormat)
	return nil
}

// resolveSettings returns the effective level and format for the configured values, plus a description of every value
// that was not understood (and therefore replaced by the default).
func resolveSettings(env, level, format string) (string, string, []string) {
	defLevel, defFormat := devLevel, devFormat
	if env == "release" {
		defLevel, defFormat = releaseLevel, releaseFormat
	}
	var problems []string

	effLevel := strings.ToLower(strings.TrimSpace(level))
	switch effLevel {
	case "":
		effLevel = defLevel
	case "debug", "info", "warn", "error":
	case "warning":
		effLevel = "warn"
	default:
		problems = append(problems, "Basic.LogLevel / LOG_LEVEL "+strconv.Quote(level)+" is not one of debug, info, warn, error; using "+defLevel)
		effLevel = defLevel
	}

	effFormat := strings.ToLower(strings.TrimSpace(format))
	switch effFormat {
	case "":
		effFormat = defFormat
	case "json", "console":
	default:
		problems = append(problems, "Basic.LogFormat "+strconv.Quote(format)+" is not one of json, console; using "+defFormat)
		effFormat = defFormat
	}
	return effLevel, effFormat, problems
}

// stacktraceField builds a zap-style call stack field (function name + \n\t + file:line).
//
// go-common's Init does not expose the zap.AddStacktrace option, so ERROR and FATAL lines get their call stack at this
// layer. WARN and lower levels never carry a stack: they describe expected or handled conditions.
//
// skip is counted upward from the caller of this function, skipping this package's forwarding frames so that the top of the stack is the real business call site.
func stacktraceField(skip int) Field {
	pcs := make([]uintptr, 64)
	n := runtime.Callers(skip, pcs)
	if n == 0 {
		return commonlog.String("stacktrace", "")
	}
	frames := runtime.CallersFrames(pcs[:n])
	var b strings.Builder
	for {
		f, more := frames.Next()
		b.WriteString(f.Function)
		b.WriteString("\n\t")
		b.WriteString(f.File)
		b.WriteString(":")
		b.WriteString(strconv.Itoa(f.Line))
		if !more {
			break
		}
		b.WriteString("\n")
	}
	return commonlog.String("stacktrace", b.String())
}

// withStack returns a logger that carries the call stack.
// skip=4: runtime.Callers + stacktraceField + withStack + the log method that calls it.
func (cl *ContextLogger) withStack() *commonlog.ContextLogger {
	return cl.inner.WithFields(stacktraceField(4))
}

// pkgStack lets package-level log methods attach the call stack (same frame count as withStack).
func pkgStack() *commonlog.ContextLogger {
	return commonlog.WithContext(context.Background()).WithFields(stacktraceField(4))
}

// Shutdown flushes the logs; it can be called in fx OnStop.
func Shutdown(ctx context.Context) error {
	return commonlog.Shutdown(ctx)
}

// ContextLogger is a chained logger carrying trace fields.
type ContextLogger struct {
	inner *commonlog.ContextLogger
}

// WithTraceId creates a ContextLogger with trace.id.
// Upstream TraceIDKey and this repository's OtelTraceIDKey are both "trace.id", so the field is unchanged.
func WithTraceId(traceId string) *ContextLogger {
	return &ContextLogger{inner: commonlog.WithTraceId(traceId)}
}

// WithTraceIds creates a ContextLogger with trace fields.
// traceId corresponds to the HTTP Header "Trace-Id", rootTraceId to "Root-Trace-Id".
//
// Transitional dual writing of rootTraceId:
//   - root.trace.id: upstream standard naming (written by commonlog.WithTraceIds)
//   - span.id: an existing field of this repository (constant.OtelRootTraceIDKey), so that existing searches / alerts keep hitting
//
// span.id stores the root trace id, which does not match OTel semantics, but it is existing behaviour with unknown consumers, so it is not changed along with framework consolidation;
// once it is confirmed that nothing depends on it, this one can be removed to converge on the upstream naming.
func WithTraceIds(traceId, rootTraceId string) *ContextLogger {
	return &ContextLogger{
		inner: commonlog.WithTraceIds(traceId, rootTraceId).
			WithFields(commonlog.String(constant.OtelRootTraceIDKey, rootTraceId)),
	}
}

// WithFields creates a ContextLogger with only structured fields (no trace).
func WithFields(fields ...Field) *ContextLogger {
	return &ContextLogger{inner: commonlog.WithContext(context.Background()).WithFields(fields...)}
}

// WithContext extracts trace fields from ctx.
//
// Note: the default extractor of go-common v0.3.5 does not take values from the OTel span (intentionally),
// so it is currently equivalent to a logger without trace fields; to get trace fields, pass them explicitly with WithTraceIds.
func WithContext(ctx context.Context) *ContextLogger {
	return &ContextLogger{inner: commonlog.WithContext(ctx)}
}

// WithFields extends the structured fields in a chain.
func (cl *ContextLogger) WithFields(fields ...Field) *ContextLogger {
	return &ContextLogger{inner: cl.inner.WithFields(fields...)}
}

// WithError attaches an error field in a chain (the key is fixed to "error").
func (cl *ContextLogger) WithError(err error) *ContextLogger {
	return &ContextLogger{inner: cl.inner.WithError(err)}
}

// ===== 10 ContextLogger log methods (forwarded to inner) =====

func (cl *ContextLogger) Fatalf(template string, args ...interface{}) {
	cl.withStack().Fatalf(template, args...)
}
func (cl *ContextLogger) Fatal(args ...interface{}) { cl.withStack().Fatal(args...) }
func (cl *ContextLogger) Error(args ...interface{}) { cl.withStack().Error(args...) }
func (cl *ContextLogger) Errorf(template string, args ...interface{}) {
	cl.withStack().Errorf(template, args...)
}
func (cl *ContextLogger) Warnf(template string, args ...interface{}) {
	cl.inner.Warnf(template, args...)
}
func (cl *ContextLogger) Warn(args ...interface{}) { cl.inner.Warn(args...) }
func (cl *ContextLogger) Debugf(template string, args ...interface{}) {
	cl.inner.Debugf(template, args...)
}
func (cl *ContextLogger) Debug(args ...interface{}) { cl.inner.Debug(args...) }
func (cl *ContextLogger) Infof(template string, args ...interface{}) {
	cl.inner.Infof(template, args...)
}
func (cl *ContextLogger) Info(args ...interface{}) { cl.inner.Info(args...) }

// ===== 10 package-level methods (forwarded to the go-common global logger) =====

func Fatalf(template string, args ...interface{}) { pkgStack().Fatalf(template, args...) }
func Fatal(args ...interface{})                   { pkgStack().Fatal(args...) }
func Error(args ...interface{})                   { pkgStack().Error(args...) }
func Errorf(template string, args ...interface{}) { pkgStack().Errorf(template, args...) }
func Warnf(template string, args ...interface{})  { commonlog.Warnf(template, args...) }
func Warn(args ...interface{})                    { commonlog.Warn(args...) }
func Debugf(template string, args ...interface{}) { commonlog.Debugf(template, args...) }
func Debug(args ...interface{})                   { commonlog.Debug(args...) }
func Infof(template string, args ...interface{})  { commonlog.Infof(template, args...) }
func Info(args ...interface{})                    { commonlog.Info(args...) }

// CallSite returns a "site" field with the file:line (last directory + file name) of the caller skip frames above
// the function that calls CallSite. Helpers that log on behalf of their caller (response.LogError, Limiter) add it,
// because the caller field of such lines points at the helper.
func CallSite(skip int) Field {
	_, file, line, ok := runtime.Caller(skip + 1)
	if !ok {
		return commonlog.String("site", "unknown")
	}
	if i := strings.LastIndexByte(file, '/'); i >= 0 {
		if j := strings.LastIndexByte(file[:i], '/'); j >= 0 {
			file = file[j+1:]
		}
	}
	return commonlog.String("site", file+":"+strconv.Itoa(line))
}

// Recovered logs a recovered panic at ERROR with the goroutine stack of the recovery (debug.Stack, which includes the
// panicking frame) in the stacktrace field. what names the place (handler, job, goroutine); cl may be nil.
func Recovered(cl *ContextLogger, what string, value interface{}) {
	if cl == nil {
		cl = WithFields()
	}
	cl.inner.WithFields(commonlog.String("stacktrace", string(debug.Stack()))).
		Errorf("panic recovered in %s: %v", what, value)
}
