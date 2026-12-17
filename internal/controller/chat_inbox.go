package controller

import (
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	_ "github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/service"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
)

// ChatInboxController aggregated channel message pull:
//   - POST /api/v1/chat/me/inbox (ApiV1 group, goes through the encryption middleware, header pubkey authentication)
type ChatInboxController struct {
	fx.In

	ChatInboxService *service.ChatInboxService
	Route            *gin.RouterGroup `name:"api-v1"`
}

func RegisterChatInbox(c ChatInboxController) {
	r := c.Route.Group("chat/me")
	r.POST("inbox", c.GetInbox)
}

// GetInbox godoc
// @Summary Aggregated channel message pull
// @Description Paged session by requestId. On the first request (no requestId) upload all channels {since (13-digit milliseconds), channels:[{chatId, lastReadAt (seconds)}]} (<=2000); the server stages them in Redis and returns requestId + page 1; if channels is empty it enters full-enumeration mode (the server takes all joined channels itself and treats each channel's lastReadAt as 0). Paging requests {requestId, page} carry only the cursor. unreadCount is the real count over the open interval created_at>lastReadAt (msg_type=1 only, excluding the user's own); eventList is the latest 100 events per channel over the closed interval created_at>=since/1000 (all msg_type, including the user's own), ordered by created_at desc. Response {requestId, page, totalPages, hasMore, nextSince, list}.
// @Tags chat-inbox
// @Accept json
// @Produce json
// @Param pubkey header string true "User public key"
// @Param body body req.ChatInboxParams true "First request {since, channels} or paging request {requestId, page}"
// @Success 200 {object} res.Result[res.ChatInboxResponse]
// @Failure 4601 {object} xerror.Error "request params format error"
// @Failure 4602 {object} xerror.Error "Invalid parameters / channels exceeds 2000 / paging request missing requestId"
// @Failure 4604 {object} xerror.Error "Missing pubkey header"
// @Failure 6701 {object} xerror.Error "Membership check query failed"
// @Failure 6702 {object} xerror.Error "Channel message query failed"
// @Failure 6703 {object} xerror.Error "Session expired, resend the whole body"
// @Router /api/v1/chat/me/inbox [post]
func (c *ChatInboxController) GetInbox(ctx *gin.Context) {
	apiCtx := apicontext.NewApiContext(ctx)
	logger := log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId())

	pubkey := ctx.GetHeader("pubkey")
	if pubkey == "" {
		logger.Debugf("[CHAT_INBOX][MISSING_PUBKEY] path=%s", ctx.Request.URL.Path)
		response.Error(ctx, xerror.InvalidRequestHeaderError) // 4604
		return
	}

	// The request body is an object; binding failure gives 4601, business-level validation is in the service (4602)
	var params req.ChatInboxParams
	if err := ctx.ShouldBindJSON(&params); err != nil {
		logger.Debugf("[CHAT_INBOX][INVALID_BODY] path=%s err=%v", ctx.Request.URL.Path, err)
		response.Error(ctx, xerror.RequestParamsFormatError) // 4601
		return
	}

	logger.Debugf("[CHAT_INBOX][RECEIVED] path=%s since=%d page=%d channels=%d",
		ctx.Request.URL.Path, params.Since, params.Page, len(params.Channels))

	resp, err := c.ChatInboxService.GetInbox(apiCtx, params, pubkey)
	if err != nil {
		response.LogError(logger, err, "[CHAT_INBOX] get inbox failed")
		response.Error(ctx, err)
		return
	}

	response.Success(ctx, resp, 0, "success")
}
