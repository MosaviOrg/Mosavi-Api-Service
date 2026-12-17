package controller

import (
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/logmask"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/service"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
)

type ChatEphemeralConfig struct {
	fx.In

	Route         *gin.RouterGroup `name:"api-v1"`
	RouteInternal *gin.RouterGroup `name:"internal-v1"`

	Service *service.ChatEphemeralConfigService
	Env     config.Env
}

func RegisterChatEphemeralConfig(c ChatEphemeralConfig) {
	r := c.Route.Group("ephemeral")

	r.GET("/:type/:chat_id", c.GetConfig)
	r.POST("", c.SetConfig)
	// Backward-compatible route for old internal caller path:
	// /api/v1/ephemeral/internal/group/:chat_id
	// This path sits under the public /api/v1 prefix and can be reached through the gateway. Its caller (the group service)
	// signs its requests with a service key, so only trusted service public keys are let through here.
	r.GET("/internal/group/:chat_id", c.requireTrustedService, c.GetGroupConfigForGroupService)

	// /api/v1/internal/ephemeral/group/:chat_id: the /api/v1/internal group has no middleware of its own, and a gateway
	// that forwards /api/v1/* would expose it as well, so the same trusted-service check applies here.
	ri := c.RouteInternal.Group("ephemeral")
	ri.GET("/group/:chat_id", c.requireTrustedService, c.GetGroupConfigForGroupService)
}

// GetConfig gets the disappearing-message configuration of a conversation. The caller must be a participant:
// for type=dm the query parameter peerPubkey names the other participant; for type=group the caller must be a member.
func (c *ChatEphemeralConfig) GetConfig(ctx *gin.Context) {
	chatType := ctx.Param("type")
	chatId := ctx.Param("chat_id")

	apiCtx := apicontext.NewApiContext(ctx)
	config, err := c.Service.GetChatEphemeralConfig(apiCtx, chatType, chatId, ctx.Query("peerPubkey"))
	if err != nil {
		response.LogError(log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId()), err,
			"GetChatEphemeralConfig failed, type=%q", chatType)
		response.Error(ctx, err)
		return
	}

	response.Success(ctx, config, 0, "")
}

// SetConfig sets the disappearing-message configuration
func (c *ChatEphemeralConfig) SetConfig(ctx *gin.Context) {
	var request req.EphemeralConfig
	if err := ctx.ShouldBindJSON(&request); err != nil {
		response.Error(ctx, xerror.InvalidRequestHeaderError)
		return
	}

	apiCtx := apicontext.NewApiContext(ctx)
	config, err := c.Service.SetChatEphemeralConfig(apiCtx, &request)
	if err != nil {
		response.LogError(log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId()), err, "SetChatEphemeralConfig failed")
		response.Error(ctx, err)
		return
	}

	response.Success(ctx, config, 0, "")
}

// requireTrustedService lets through only requests whose Pubkey header is a trusted backend service public key
// (behind the gateway the Pubkey header has been verified)
func (c *ChatEphemeralConfig) requireTrustedService(ctx *gin.Context) {
	pubkey := ctx.GetHeader("Pubkey")
	if !c.Env.IsTrustedServicePubkey(pubkey) {
		response.LogError(requestLogger(ctx), xerror.GroupQueryForbidden,
			"internal ephemeral route rejected: caller is not a trusted service, pubkey=%s", logmask.Pubkey(pubkey))
		response.Error(ctx, xerror.GroupQueryForbidden)
		ctx.Abort()
		return
	}
	ctx.Next()
}

// GetGroupConfigForGroupService is called internally by the group service and only reads the chat_ephemeral_configs table
func (c *ChatEphemeralConfig) GetGroupConfigForGroupService(ctx *gin.Context) {
	chatId := ctx.Param("chat_id")
	if chatId == "" {
		response.Error(ctx, xerror.InvalidGroupIDError)
		return
	}

	apiCtx := apicontext.NewApiContext(ctx)
	config, err := c.Service.GetGroupConfigForGroupService(apiCtx, chatId)
	if err != nil {
		response.LogError(log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId()), err, "GetGroupConfigForGroupService failed")
		response.Error(ctx, err)
		return
	}

	response.Success(ctx, config, 0, "")
}
