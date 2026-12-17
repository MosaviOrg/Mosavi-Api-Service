package controller

import (
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/service"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/request"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
)

// EventDeletionInternalController provides the endpoint that clears messages along with a block.
// Mounted on the CMSInternalV1 (/internal/v1) group, with no encryption middleware and no self-authentication.
type EventDeletionInternalController struct {
	fx.In

	EventDeletionService *service.EventDeletionService
	Route                *gin.RouterGroup `name:"cms-internal-v1"`
}

func RegisterEventDeletionInternal(c EventDeletionInternalController) {
	c.Route.POST("/events/deletions", c.DeleteMemberEvents)
}

// DeleteMemberEvents godoc
// @Summary Delete member events by filter (internal)
// @Description Internal service-to-service call that deletes the recent channel messages of blocked users by pubkeys + channelId + time window, and publishes a kind5 deletion event to the Relay. No match is treated as idempotent success. Governed by the internal network / gateway; no self-authentication.
// @Tags event-deletion
// @Accept json
// @Produce json
// @Param body body req.DeleteMemberEventsParams true "channelId / pubkeys[] / windowHours (optional, default 24)"
// @Success 200 {object} res.DeleteMemberEventsResponse
// @Failure 4601 {object} xerror.Error "request params format error"
// @Failure 4602 {object} xerror.Error "request params validate error"
// @Failure 6711 {object} xerror.Error "Failed to query deletable events"
// @Failure 6712 {object} xerror.Error "Failed to publish kind5 to relays"
// @Router /internal/v1/events/deletions [post]
func (c *EventDeletionInternalController) DeleteMemberEvents(ctx *gin.Context) {
	apiCtx := apicontext.NewApiContext(ctx)
	logger := log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId())

	params, err := request.BodyParse[req.DeleteMemberEventsParams](ctx)
	if err != nil {
		logger.Debugf("[EVENT_DELETION][INVALID_BODY] path=%s err=%v", ctx.Request.URL.Path, err)
		response.Error(ctx, err)
		return
	}

	logger.Debugf("[EVENT_DELETION][RECEIVED] path=%s channel=%s authors=%d window=%d",
		ctx.Request.URL.Path, params.ChannelId, len(params.Pubkeys), params.WindowHours)

	resp, err := c.EventDeletionService.DeleteMemberEvents(apiCtx, params.ChannelId, params.Pubkeys, params.WindowHours)
	if err != nil {
		response.LogError(logger, err, "[EVENT_DELETION] delete member events failed, channel=%s", params.ChannelId)
		response.Error(ctx, err)
		return
	}

	response.Success(ctx, resp, 0, "success")
}
