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

// PreferenceController provides the my-preferences endpoints (ApiV1 encrypted group, header pubkey authentication):
//   - updateMyPreferences (PUT /api/v1/me/preferences)
//   - getMyPreferences (GET /api/v1/me/preferences)
type PreferenceController struct {
	fx.In

	PreferenceService *service.PreferenceService
	Route             *gin.RouterGroup `name:"api-v1"`
}

func RegisterPreference(c PreferenceController) {
	u := c.Route.Group("me")
	u.GET("preferences", c.GetMyPreferences)
	u.PUT("preferences", c.UpdateMyPreferences)
}

// GetMyPreferences godoc
// @Summary Fetch my preferences (combined)
// @Description Read the current user's preferences; if there is no preference row, the default requireApproval=false is returned. Requires the pubkey header.
// @Tags user-preference
// @Produce json
// @Param pubkey header string true "User public key"
// @Success 200 {object} res.Result[res.MyPreferences]
// @Failure 4604 {object} xerror.Error "Missing pubkey header"
// @Failure 6611 {object} xerror.Error "Preference query failed"
// @Router /api/v1/me/preferences [get]
func (c *PreferenceController) GetMyPreferences(ctx *gin.Context) {
	apiCtx := apicontext.NewApiContext(ctx)
	logger := log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId())

	pubkey := ctx.GetHeader("pubkey")
	if pubkey == "" {
		logger.Debugf("[PREFERENCE_GET][MISSING_PUBKEY] path=%s", ctx.Request.URL.Path)
		response.Error(ctx, xerror.InvalidRequestHeaderError) // 4604
		return
	}

	data, err := c.PreferenceService.GetMyPreferences(apiCtx, pubkey)
	if err != nil {
		response.LogError(logger, err, "[PREFERENCE_GET] failed")
		response.Error(ctx, err)
		return
	}

	response.Success(ctx, data, 0, "success")
}

// UpdateMyPreferences godoc
// @Summary Update my preferences
// @Description Update the current user's preferences (phase 1, requireApproval only). Requires the pubkey header.
// @Tags user-preference
// @Accept json
// @Produce json
// @Param pubkey header string true "User public key"
// @Param body body req.UpdateMyPreferencesParams true "Preferences"
// @Success 200 {object} res.Result[any]
// @Failure 4601 {object} xerror.Error "requireApproval missing / not a boolean"
// @Failure 4604 {object} xerror.Error "Missing pubkey header"
// @Failure 6612 {object} xerror.Error "Preference write failed"
// @Router /api/v1/me/preferences [put]
func (c *PreferenceController) UpdateMyPreferences(ctx *gin.Context) {
	apiCtx := apicontext.NewApiContext(ctx)
	logger := log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId())

	pubkey := ctx.GetHeader("pubkey")
	if pubkey == "" {
		logger.Debugf("[PREFERENCE_UPDATE][MISSING_PUBKEY] path=%s", ctx.Request.URL.Path)
		response.Error(ctx, xerror.InvalidRequestHeaderError) // 4604
		return
	}

	params, err := request.BodyParse[req.UpdateMyPreferencesParams](ctx) // 4601/4602
	if err != nil {
		logger.Debugf("[PREFERENCE_UPDATE][INVALID_BODY] err=%v", err)
		response.Error(ctx, err)
		return
	}

	if err := c.PreferenceService.UpdateMyPreferences(apiCtx, *params.RequireApproval, pubkey); err != nil {
		response.LogError(logger, err, "[PREFERENCE_UPDATE] failed")
		response.Error(ctx, err)
		return
	}

	response.Success(ctx, gin.H{}, 0, "success")
}
