package middlewares

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
)

// Logger outputs the HTTP access log.
//
// It goes through the unified internal/pkg/log (i.e. go-common/log), the same logger, the same format and
// the same trace field names (trace.id / root.trace.id) as the business logs - previously this file built its own zap instance, and access logs
// and business logs ran in two separate pipelines with different field names, so they did not line up when searching by trace.
//
// The trace is taken from apicontext (read only, never constructed: here we are already after c.Next() and the response has been written, so constructing again would
// trigger the side effect of writing the response header). For requests that did not go through apicontext (not encrypted and the handler does not take an
// ApiContext) the trace fields are empty, and the log is still produced as usual.
//
// One line per request is DEBUG; a slow request (over slowRequest) or an HTTP 5xx is INFO, so that the access log costs
// nothing at the default level and still shows the requests worth a look.
func Logger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()

		c.Next()

		elapsed := time.Since(start)
		traceId, rootTraceId := apicontext.TraceIdsFromGin(c)
		line := log.WithTraceIds(traceId, rootTraceId).
			WithFields(
				log.Int("status", c.Writer.Status()),
				log.String("method", c.Request.Method),
				// path only: the query string, the client IP and the user agent are not logged
				log.String("path", c.Request.URL.Path),
				// Use String rather than Duration: the original self-built logger used the NewDevelopmentConfig
				// StringDurationEncoder (outputs "12.3ms"), while go-common uses
				// SecondsDurationEncoder (outputs 0.0123); switching directly would break existing elapsed greps / dashboards
				log.String("elapsed", elapsed.String()),
				log.Int64("content_length", c.Request.ContentLength),
				log.String("errors", c.Errors.ByType(gin.ErrorTypePrivate).String()),
			)
		if accessLogAtInfo(c.Writer.Status(), elapsed) {
			line.Info("request")
			return
		}
		line.Debug("request")
	}
}

// slowRequest is the duration above which a request is written to the access log at INFO.
const slowRequest = time.Second

// accessLogAtInfo reports whether the access line of a request is written at INFO (slow or server error) rather than DEBUG.
func accessLogAtInfo(status int, elapsed time.Duration) bool {
	return status >= 500 || elapsed > slowRequest
}
