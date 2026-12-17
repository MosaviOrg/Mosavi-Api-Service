package controller

import (
	"fmt"
	"strings"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/response"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/web"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
)

type VersionUpdate struct {
	fx.In

	Route  *gin.RouterGroup `name:"api-v1"`
	Config config.Env
}

func RegisterVersionUpdate(c VersionUpdate) {
	u := c.Route.Group("version_update")

	u.GET("*language", c.GetVersionUpdate)
}

var versionUpdateLanguages = []string{"zh-Hant", "zh-Hans", "ja", "en"}

// GetVersionUpdate godoc
// @Summary VersionUpdate get
// @Description VersionUpdate get
// @Tags VersionUpdate
// @Accept  application/json
// @Produce application/json
// @Success 200 {object} res.Result[res.VersionUpdateDataByLatestResponse] "success"
// @Failure 4600 {object} xerror.Error "internal server error"
// @Router /api/v1/version_update/{language} [get]
func (c *VersionUpdate) GetVersionUpdate(ctx *gin.Context) {
	language := strings.TrimPrefix(ctx.Param("language"), "/")
	if language == "" || !isValidLanguage(language, versionUpdateLanguages) {
		language = "en"
	}

	userAgent := ctx.GetHeader("User-Agent")
	url := fmt.Sprintf(c.Config.Cms.MossVersionUpdateUrl, language)
	// Build the request headers
	var headers = map[string]string{
		"User-Agent": userAgent, // pass User-Agent through
	}
	VersionUpdateResponse, err := web.GetAPI[res.VersionUpdateDataByLatestResponse](url, headers)
	if err != nil {
		response.LogError(requestLogger(ctx), err, "[VersionUpdate] CMS query failed, language=%s", language)
		response.Error(ctx, err)
	} else {
		response.Success(ctx, VersionUpdateResponse.VersionUpdateDataByLatest, 0, "")
	}
}
