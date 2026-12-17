package controller

import (
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/service"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
)

// DisappearingMessageController handles disappearing message related requests
type DisappearingMessageController struct {
	fx.In

	Service *service.DisappearingMessageService
	Route   *gin.RouterGroup `name:"api-v1"`
}

// RegisterDisappearingMessage registers the disappearing message routes
func RegisterDisappearingMessage(c DisappearingMessageController) {
	r := c.Route.Group("/dismsg")
	r.POST("/status", c.GetStatus)
	r.POST("/open", c.UpdateStatus)
}

// GetStatus handles the POST /dismsg/status request
func (c *DisappearingMessageController) GetStatus(ctx *gin.Context) {
	var reqBody req.GetDisappearingMessageStatusRequest
	if err := ctx.ShouldBindJSON(&reqBody); err != nil {
		response.Error(ctx, xerror.RequestParamsFormatError)
		return
	}

	if len(reqBody.Events) > 100 {
		reqBody.Events = reqBody.Events[:100] // Only process first 100 events
	}

	userPubkey := ctx.GetHeader("Pubkey")
	if userPubkey == "" {
		response.Error(ctx, xerror.InvalidRequestHeaderError)
		return
	}

	results, err := c.Service.GetStatus(ctx, userPubkey, reqBody.Events)
	if err != nil {
		response.LogError(requestLogger(ctx), err, "disappearing message status failed")
		response.Error(ctx, err)
		return
	}

	response.Success(ctx, res.GetDisappearingMessageStatusResponse{
		Results: results,
	}, 0, "getDisappearingMessageStatusSuccess")
}

// UpdateStatus handles the POST /dismsg/open request
func (c *DisappearingMessageController) UpdateStatus(ctx *gin.Context) {
	var reqBody req.UpdateDisappearingMessageStatusRequest
	if err := ctx.ShouldBindJSON(&reqBody); err != nil {
		response.Error(ctx, xerror.RequestParamsFormatError)
		return
	}

	if len(reqBody.Events) > 100 {
		reqBody.Events = reqBody.Events[:100] // Only process first 100 events
	}

	userPubkey := ctx.GetHeader("Pubkey")
	if userPubkey == "" {
		response.Error(ctx, xerror.InvalidRequestHeaderError)
		return
	}

	results, err := c.Service.UpdateStatus(ctx, userPubkey, reqBody.Events)
	if err != nil {
		response.LogError(requestLogger(ctx), err, "disappearing message open failed")
		response.Error(ctx, err)
		return
	}

	response.Success(ctx, res.UpdateDisappearingMessageStatusResponse{
		Results: results,
	}, 0, "updateDisappearingMessageStatusSuccess")
}
