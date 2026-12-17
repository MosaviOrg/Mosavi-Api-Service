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

// UserProfileController provides the user profile write endpoints (ApiV1 encrypted group, header pubkey authentication):
//   - createMyProfile (POST /api/v1/me/profile)
//   - updateMyProfile (PUT /api/v1/me/profile)
type UserProfileController struct {
	fx.In

	UserProfileService *service.UserProfileService
	Route              *gin.RouterGroup `name:"api-v1"`
}

func RegisterUserProfile(c UserProfileController) {
	u := c.Route.Group("me")
	u.POST("profile", c.CreateMyProfile)
	u.PUT("profile", c.UpdateMyProfile)
}

// CreateMyProfile godoc
// @Summary Create the current user's profile
// @Description The client submits a kind=0 metadata event; after checking that the user does not exist, the supported fields are saved and published to the Relay. Requires the pubkey header; metadata.pubkey must match it and pass signature verification.
// @Tags user-profile
// @Accept json
// @Produce json
// @Param pubkey header string true "User public key"
// @Param body body req.CreateMyProfileParams true "metadata event (kind=0)"
// @Success 200 {object} res.Result[any]
// @Failure 4601 {object} xerror.Error "request params format error"
// @Failure 4602 {object} xerror.Error "content parse failed / name missing / kind is not 0"
// @Failure 4604 {object} xerror.Error "Missing pubkey header"
// @Failure 6602 {object} xerror.Error "metadata.pubkey mismatch or invalid signature"
// @Failure 6603 {object} xerror.Error "Failed to save user profile"
// @Failure 6604 {object} xerror.Error "Relay publish failed"
// @Failure 6605 {object} xerror.Error "User profile already exists"
// @Router /api/v1/me/profile [post]
func (c *UserProfileController) CreateMyProfile(ctx *gin.Context) {
	apiCtx := apicontext.NewApiContext(ctx)
	logger := log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId())

	pubkey := ctx.GetHeader("pubkey")
	if pubkey == "" {
		logger.Debugf("[USER_PROFILE_CREATE][MISSING_PUBKEY] path=%s", ctx.Request.URL.Path)
		response.Error(ctx, xerror.InvalidRequestHeaderError) // 4604
		return
	}

	params, err := request.BodyParse[req.CreateMyProfileParams](ctx) // 4601/4602
	if err != nil {
		logger.Debugf("[USER_PROFILE_CREATE][INVALID_BODY] path=%s err=%v", ctx.Request.URL.Path, err)
		response.Error(ctx, err)
		return
	}

	logger.Debugf("[USER_PROFILE_CREATE][RECEIVED] path=%s", ctx.Request.URL.Path)

	if err := c.UserProfileService.CreateMyProfile(apiCtx, params, pubkey); err != nil {
		response.LogError(logger, err, "[USER_PROFILE_CREATE] failed")
		response.Error(ctx, err)
		return
	}

	response.Success(ctx, gin.H{}, 0, "success")
}

// UpdateMyProfile godoc
// @Summary Update the current user's profile
// @Description The client submits a kind=0 metadata event; the supported fields are saved (only fields present in content are updated, absent fields stay unchanged) and then published to the Relay. Requires the pubkey header; metadata.pubkey must match it and pass signature verification.
// @Tags user-profile
// @Accept json
// @Produce json
// @Param pubkey header string true "User public key"
// @Param body body req.UpdateMyProfileParams true "metadata event (kind=0)"
// @Success 200 {object} res.Result[any]
// @Failure 4601 {object} xerror.Error "request params format error"
// @Failure 4602 {object} xerror.Error "content parse failed / name missing / kind is not 0"
// @Failure 4604 {object} xerror.Error "Missing pubkey header"
// @Failure 6602 {object} xerror.Error "metadata.pubkey mismatch or invalid signature"
// @Failure 6603 {object} xerror.Error "Failed to save user profile"
// @Failure 6604 {object} xerror.Error "Relay publish failed"
// @Router /api/v1/me/profile [put]
func (c *UserProfileController) UpdateMyProfile(ctx *gin.Context) {
	apiCtx := apicontext.NewApiContext(ctx)
	logger := log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId())

	pubkey := ctx.GetHeader("pubkey")
	if pubkey == "" {
		logger.Debugf("[USER_PROFILE_UPDATE][MISSING_PUBKEY] path=%s", ctx.Request.URL.Path)
		response.Error(ctx, xerror.InvalidRequestHeaderError) // 4604
		return
	}

	params, err := request.BodyParse[req.UpdateMyProfileParams](ctx) // 4601/4602
	if err != nil {
		logger.Debugf("[USER_PROFILE_UPDATE][INVALID_BODY] path=%s err=%v", ctx.Request.URL.Path, err)
		response.Error(ctx, err)
		return
	}

	logger.Debugf("[USER_PROFILE_UPDATE][RECEIVED] path=%s", ctx.Request.URL.Path)

	if err := c.UserProfileService.UpdateMyProfile(apiCtx, params, pubkey); err != nil {
		response.LogError(logger, err, "[USER_PROFILE_UPDATE] failed")
		response.Error(ctx, err)
		return
	}

	response.Success(ctx, gin.H{}, 0, "success")
}
