package controller

import (
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	_ "github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/service"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/request"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
)

// ChatMessageController channel message sync / history query:
//   - GET /api/v1/chat/me/events/sync (incremental sync)
//   - GET /api/v1/chat/me/messages (single-channel history, paging backward / forward)
//
// Both use header pubkey authentication and go through the encryption middleware of the ApiV1 group.
type ChatMessageController struct {
	fx.In

	ChatMessageService *service.ChatMessageService
	Route              *gin.RouterGroup `name:"api-v1"`
}

func RegisterChatMessage(c ChatMessageController) {
	r := c.Route.Group("chat/me")
	r.GET("events/sync", c.GetEventsSync)
	r.GET("messages", c.GetChannelMessages)
}

// GetEventsSync godoc
// @Summary Channel message sync
// @Description Incrementally sync the channel events (kind=4001) a user has received. Takes since (13-digit milliseconds, createdAt of the last item of the previous sync, 0 on first sync). Returns events of all joined channels with created_at>=since/1000, in ascending created_at order, capped at 500 by the server; the client continues with since=nextSince until hasMore=false and deduplicates by event.id.
// @Tags chat-message
// @Produce json
// @Param pubkey header string true "User public key"
// @Param since query int64 false "13-digit milliseconds, 0 on first sync"
// @Success 200 {object} res.Result[res.ChatEventsResponse]
// @Failure 4602 {object} xerror.Error "Invalid since"
// @Failure 4604 {object} xerror.Error "Missing pubkey header"
// @Failure 6702 {object} xerror.Error "Event query failed"
// @Router /api/v1/chat/me/events/sync [get]
func (c *ChatMessageController) GetEventsSync(ctx *gin.Context) {
	apiCtx := apicontext.NewApiContext(ctx)
	logger := log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId())

	pubkey := ctx.GetHeader("pubkey")
	if pubkey == "" {
		logger.Debugf("[CHAT_MSG_SYNC][MISSING_PUBKEY] path=%s", ctx.Request.URL.Path)
		response.Error(ctx, xerror.InvalidRequestHeaderError) // 4604
		return
	}

	params, err := request.QueryParser[req.EventsSyncParams](ctx)
	if err != nil {
		logger.Debugf("[CHAT_MSG_SYNC][INVALID_QUERY] err=%v", err)
		response.Error(ctx, err) // 4601 / 4602
		return
	}

	resp, err := c.ChatMessageService.SyncEvents(apiCtx, params, pubkey)
	if err != nil {
		response.LogError(logger, err, "[CHAT_MSG_SYNC] sync events failed")
		response.Error(ctx, err)
		return
	}
	response.Success(ctx, resp, 0, "success")
}

// GetChannelMessages godoc
// @Summary Chat history message query
// @Description Query the history messages (kind=4001) of a given channel. Takes since (13-digit milliseconds), chatId (required), direction (before/after), pageSize (1..200). after takes created_at>=since/1000 and before takes <=since/1000; both return in ascending created_at order; a result count <pageSize means the boundary was reached; the client deduplicates by (createdAt,messageId).
// @Tags chat-message
// @Produce json
// @Param pubkey header string true "User public key"
// @Param since query int64 true "13-digit milliseconds, query anchor"
// @Param chatId query string true "Channel ID"
// @Param direction query string true "before / after"
// @Param pageSize query int true "1..200"
// @Success 200 {object} res.Result[res.ChatEventsResponse]
// @Failure 4602 {object} xerror.Error "Invalid parameters / missing chatId / invalid direction / pageSize out of range"
// @Failure 4604 {object} xerror.Error "Missing pubkey header"
// @Failure 6702 {object} xerror.Error "Event query failed"
// @Router /api/v1/chat/me/messages [get]
func (c *ChatMessageController) GetChannelMessages(ctx *gin.Context) {
	apiCtx := apicontext.NewApiContext(ctx)
	logger := log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId())

	pubkey := ctx.GetHeader("pubkey")
	if pubkey == "" {
		logger.Debugf("[CHAT_MSG_HISTORY][MISSING_PUBKEY] path=%s", ctx.Request.URL.Path)
		response.Error(ctx, xerror.InvalidRequestHeaderError) // 4604
		return
	}

	params, err := request.QueryParser[req.ChannelMessagesParams](ctx)
	if err != nil {
		logger.Debugf("[CHAT_MSG_HISTORY][INVALID_QUERY] err=%v", err)
		response.Error(ctx, err) // 4601 / 4602
		return
	}

	resp, err := c.ChatMessageService.QueryMessages(apiCtx, params, pubkey)
	if err != nil {
		response.LogError(logger, err, "[CHAT_MSG_HISTORY] query messages failed")
		response.Error(ctx, err)
		return
	}
	response.Success(ctx, resp, 0, "success")
}
