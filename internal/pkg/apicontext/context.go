// Package apicontext is the Mosavi-Api-Service ApiContext adaptation layer.
//
// Business code accesses the go-common apicontext through this package; this file is a thin wrapper that forwards to
// github.com/MosaviOrg/Mosavi-Go-Common/apicontext and keeps this repository's API shape
// (the same pattern as internal/pkg/apicontext of Mosavi-Channel-Service).
//
// Two additions of this layer relative to upstream:
//   - ClientIP / RemoteAddr / Path: not in the upstream ApiContext, taken from gin.Context
//   - the default TraceId is taken from gin requestid: guarantees that repeated construction within one request yields the same id
package apicontext

import (
	"context"
	"net/http"

	commonapi "github.com/MosaviOrg/Mosavi-Go-Common/apicontext"
	"github.com/gin-contrib/requestid"
	"github.com/gin-gonic/gin"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/constant"
)

// ApiContext is the general business-side context, carrying the trace ID and the caller identity.
type ApiContext struct {
	context.Context
	inner *commonapi.ApiContext

	TraceId      string
	RootTraceId  string
	UserAgent    commonapi.UserAgentInfo // information parsed from the User-Agent
	Pubkey       string                  // user public key
	DeviceID     string                  // device ID
	RawUserAgent string                  // raw User-Agent string
	ClientIP     string                  // caller IP (gin ClientIP; when no trusted proxy is configured it comes from X-Forwarded-For and can be forged)
	RemoteAddr   string                  // TCP peer address (cannot be forged; corroborates ClientIP in forensics)
	Path         string                  // request path (used to tell entries apart when one handler is mounted on several routes)
}

func wrap(inner *commonapi.ApiContext) *ApiContext {
	return &ApiContext{
		Context:      inner.Context,
		inner:        inner,
		TraceId:      inner.TraceId,
		RootTraceId:  inner.RootTraceId,
		UserAgent:    inner.UserAgent,
		Pubkey:       inner.Pubkey,
		DeviceID:     inner.DeviceID,
		RawUserAgent: inner.UserAgent.RawUserAgent,
	}
}

// NewApiContext creates an ApiContext from the HTTP Request.
// It prefers the Trace-Id header as TraceId and Root-Trace-Id as RootTraceId;
// if absent it falls back to gin requestid and writes it to the response header for the client.
//
// It falls back to requestid rather than generating a new UUID so that repeated construction within one request yields the same TraceId:
// this function is called several times within one request (once by EncryptMiddleware, once more by the handler), and upstream
// NewApiContext generates a new UUID when it cannot read the request header and does not write it back, so every call differs - logs would be scattered
// across several ids, and the response header would be overwritten by the last call. The requestid middleware (registered globally, runs before this function)
// writes the id back to the request header after generating it, so requestid.Get(c) is idempotent within one request.
//
// A side effect is that TraceId and X-Request-ID have the same value, merging the two identifiers so no cross-conversion is needed when investigating;
// when the client passes Trace-Id explicitly it is still used as is (the two then differ, which tells the source apart).
func NewApiContext(c *gin.Context) *ApiContext {
	// When the client does not send Trace-Id, fill the request header with requestid so that upstream reads an idempotent value
	if c != nil && c.Request != nil && c.Request.Header.Get(constant.HeaderTraceID) == "" {
		if rid := requestid.Get(c); rid != "" {
			c.Request.Header.Set(constant.HeaderTraceID, rid)
		}
	}

	apiCtx := wrap(commonapi.NewApiContext(c))

	if c == nil || c.Request == nil {
		log.WithTraceIds(apiCtx.TraceId, apiCtx.RootTraceId).
			Debug("[ApiContext] TraceIds generated (no request)")
		return apiCtx
	}

	// Source information added by this layer (not in the upstream ApiContext): used for forensics by source in miss logs.
	// RemoteAddr is recorded as well - this repository does not configure SetTrustedProxies, so gin trusts all proxies by default,
	// ClientIP() takes the leftmost X-Forwarded-For value directly, which the caller can forge arbitrarily;
	// RemoteAddr is the TCP peer and cannot be forged; recording both is what gives forensic value.
	apiCtx.ClientIP = c.ClientIP()
	apiCtx.RemoteAddr = c.Request.RemoteAddr
	apiCtx.Path = c.Request.URL.Path

	traceIdHeader := c.Request.Header.Get(constant.HeaderTraceID)
	rootTraceIdHeader := c.Request.Header.Get(constant.HeaderRootTraceID)
	logger := log.WithTraceIds(apiCtx.TraceId, apiCtx.RootTraceId)
	switch {
	case traceIdHeader == "" && rootTraceIdHeader == "":
		logger.Debugf("[ApiContext] TraceIds generated (no headers) - TraceId: %s, RootTraceId: %s", apiCtx.TraceId, apiCtx.RootTraceId)
	case traceIdHeader != "" && rootTraceIdHeader == "":
		logger.Debugf("[ApiContext] Root-Trace-Id set from Trace-Id - TraceId: %s, RootTraceId: %s", apiCtx.TraceId, apiCtx.RootTraceId)
	case traceIdHeader == "" && rootTraceIdHeader != "":
		logger.Debugf("[ApiContext] Trace-Id generated, Root-Trace-Id from header - TraceId: %s, RootTraceId: %s", apiCtx.TraceId, apiCtx.RootTraceId)
	default:
		logger.Debugf("[ApiContext] TraceIds from headers - TraceId: %s, RootTraceId: %s", apiCtx.TraceId, apiCtx.RootTraceId)
	}

	return apiCtx
}

// TraceIdsFromGin returns the TraceId / RootTraceId of this request.
//
// It only reads and never constructs - for scenarios such as access logs that run after c.Next(): the response has already been written,
// and going through NewApiContext again would trigger the side effect of writing the response header (too late, and it would raise a warning).
//
// Values are consistent with NewApiContext: the request header first (passed by the client, or the requestid filled in by an earlier construction),
// then requestid itself; RootTraceId defaults to the same value as TraceId, consistent with the upstream fill rule.
func TraceIdsFromGin(c *gin.Context) (traceId, rootTraceId string) {
	if c == nil || c.Request == nil {
		return "", ""
	}
	traceId = c.Request.Header.Get(constant.HeaderTraceID)
	if traceId == "" {
		traceId = requestid.Get(c)
	}
	rootTraceId = c.Request.Header.Get(constant.HeaderRootTraceID)
	if rootTraceId == "" {
		rootTraceId = traceId
	}
	return traceId, rootTraceId
}

// New creates a new ApiContext with a Background context and a newly generated UUID.
func New() *ApiContext {
	return wrap(commonapi.New())
}

// Detach creates a copy of the ApiContext detached from the HTTP request lifecycle (context.WithoutCancel).
// Used for asynchronous tasks that must keep running after the handler has returned.
func (ctx *ApiContext) Detach() *ApiContext {
	return ctx.carryOver(wrap(ctx.inner.Detach()))
}

// Trace creates a child ApiContext that keeps RootTraceId and generates a new TraceId.
func (ctx *ApiContext) Trace() *ApiContext {
	return ctx.carryOver(wrap(ctx.inner.Trace()))
}

// carryOver carries the fields added by this layer into the derived instance.
// wrap only copies the upstream fields; without this step the source information in child traces / asynchronous tasks would silently become empty strings,
// with no hint at compile time.
func (ctx *ApiContext) carryOver(next *ApiContext) *ApiContext {
	next.ClientIP = ctx.ClientIP
	next.RemoteAddr = ctx.RemoteAddr
	next.Path = ctx.Path
	return next
}

// GetTraceId gets the current TraceId
func (ctx *ApiContext) GetTraceId() string { return ctx.TraceId }

// GetRootTraceId gets the root-level TraceId
func (ctx *ApiContext) GetRootTraceId() string { return ctx.RootTraceId }

// GetUserAgent returns the structured UA
func (ctx *ApiContext) GetUserAgent() commonapi.UserAgentInfo { return ctx.UserAgent }

// GetPubkey returns the Pubkey
func (ctx *ApiContext) GetPubkey() string { return ctx.Pubkey }

// GetDeviceID returns the DeviceID
func (ctx *ApiContext) GetDeviceID() string { return ctx.DeviceID }

// GetRawUserAgent returns the raw UA string
func (ctx *ApiContext) GetRawUserAgent() string { return ctx.RawUserAgent }

// WriteTraceIdsToRequest writes TraceId and RootTraceId into the downstream request headers (for cross-service forwarding).
func (ctx *ApiContext) WriteTraceIdsToRequest(r *http.Request) {
	ctx.inner.WriteTraceIdsToRequest(r)
}
