package controller

import (
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	_ "github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/logmask"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/service"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/request"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
)

type UserAccountDeactivate struct {
	fx.In

	UserAccountDeactivateService *service.UserAccountDeactivateService
	Config                       config.Env
	Route                        *gin.RouterGroup `name:"api-v1"`
}

func RegisterUserAccountDeactivate(c UserAccountDeactivate) {
	u := c.Route.Group("user")

	u.POST("terminate", c.UserAccountDeactivate)
}

// UserAccountDeactivate Save godoc
// @Summary Submit UserAccountDeactivate to the server
// @Description Submit UserAccountDeactivate to the server
// @Tags UserAccountDeactivate
// @Accept json
// @Produce json
// @Param pubkey header string true "Public Key"
// @Param UserAccountDeactivate body req.PostUserAccountDeactivateParams false "Transaction type"
// @Success 0 ""
// @Failure 4801 {object} xerror.Error "UserAccountDeactivate save failure"
// @Failure 4802 {object} xerror.Error "Content is required"
// @Failure 4803 {object} xerror.Error "UserAccountDeactivate is limited"
// @Failure 4804 {object} xerror.Error "UserAccountDeactivate limit query failure"
// @Router /api/v1/UserAccountDeactivate [post]
func (c *UserAccountDeactivate) UserAccountDeactivate(ctx *gin.Context) {
	pubkey := ctx.GetHeader("pubkey")
	if pubkey == "" {
		response.Error(ctx, xerror.RequestParamsValidateError)
		return
	}

	data, err := request.BodyParse[req.PostUserAccountDeactivateParams](ctx)
	if err != nil {
		requestLogger(ctx).Debugf("[UserAccountDeactivate_ENTRY][INVALID_BODY] path=%s err=%v", ctx.Request.URL.Path, err)
		response.Error(ctx, err)
		return
	}

	// Pass the request headers through
	userAgent := ctx.GetHeader("User-Agent")
	// Build the request headers
	var headers = map[string]string{
		"User-Agent": userAgent, // pass User-Agent through
		"pubkey":     pubkey,
	}

	apiCtx := apicontext.NewApiContext(ctx)

	logger := log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId())
	if err := c.UserAccountDeactivateService.UserAccountDeactivate(apiCtx, data, headers); err != nil {
		response.LogError(logger, err, "[UserAccountDeactivate_ENTRY][SAVE_FAILED] pubkey=%s", logmask.Pubkey(pubkey))
		response.Error(ctx, err)
	} else {
		logger.Infof("[UserAccountDeactivate_ENTRY][SAVE_SUCCESS] pubkey=%s", logmask.Pubkey(pubkey))
		response.Success(ctx, "", 0, "")
	}
}
