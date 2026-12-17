package controller

import (
	"github.com/gin-gonic/gin"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
)

// requestLogger returns a logger with the trace ids of the request (the same ids as the access log line), for
// handlers that do not build an ApiContext.
func requestLogger(ctx *gin.Context) *log.ContextLogger {
	return log.WithTraceIds(apicontext.TraceIdsFromGin(ctx))
}
