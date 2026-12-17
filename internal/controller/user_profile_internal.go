package controller

import (
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/service"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/request"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
)

// UserProfileInternalController provides the internal endpoint that queries user profiles in bulk by public key.
// Mounted on the CMSInternalV1 (/internal/v1) group, with no encryption middleware and no self-authentication.
type UserProfileInternalController struct {
	fx.In

	UserProfileInternalService *service.UserProfileInternalService
	Route                      *gin.RouterGroup `name:"cms-internal-v1"`
}

func RegisterUserProfileInternal(c UserProfileInternalController) {
	c.Route.POST("/users/profiles", c.GetUserProfilesByPubkeys)
}

// GetUserProfilesByPubkeys godoc
// @Summary Query user profiles in bulk by public key (internal)
// @Description Internal service-to-service call that queries user profiles in bulk by pubkeys. Pubkeys that are not found are omitted from profiles; if none are found, an empty array is returned and it is still a success. Governed by the internal network / gateway; no self-authentication.
// @Tags user-profile
// @Accept json
// @Produce json
// @Param body body req.GetUserProfilesParams true "List of public keys to query (64-character HEX, non-empty, at most 100)"
// @Success 200 {object} res.Result[res.GetUserProfilesResponse]
// @Failure 4601 {object} xerror.Error "request params format error"
// @Failure 4602 {object} xerror.Error "request params validate error"
// @Failure 6601 {object} xerror.Error "Failed to query user profiles"
// @Router /internal/v1/users/profiles [post]
func (c *UserProfileInternalController) GetUserProfilesByPubkeys(ctx *gin.Context) {
	apiCtx := apicontext.NewApiContext(ctx)
	logger := log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId())

	params, err := request.BodyParse[req.GetUserProfilesParams](ctx)
	if err != nil {
		logger.Debugf("[USER_PROFILE_INTERNAL][INVALID_BODY] path=%s err=%v", ctx.Request.URL.Path, err)
		response.Error(ctx, err)
		return
	}

	logger.Debugf("[USER_PROFILE_INTERNAL][RECEIVED] path=%s count=%d", ctx.Request.URL.Path, len(params.Pubkeys))

	profiles, err := c.UserProfileInternalService.GetProfilesByPubkeys(apiCtx, params.Pubkeys)
	if err != nil {
		response.LogError(logger, err, "[USER_PROFILE_INTERNAL] get profiles failed, count=%d", len(params.Pubkeys))
		response.Error(ctx, err)
		return
	}

	response.Success(ctx, res.GetUserProfilesResponse{Profiles: profiles}, 0, "success")
}
