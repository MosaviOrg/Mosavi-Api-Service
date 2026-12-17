package controller

import (
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	_ "github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/service"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/request"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
)

type TranslateProcess struct {
	fx.In

	TranslateProcessService *service.TranslateProcessService
	Config                  config.Env
	Route                   *gin.RouterGroup `name:"api-v1"`
}

func RegisterTranslateProcess(c TranslateProcess) {
	c.Route.POST("/translateProcess/:language", c.TranslateProcess)
}

var translateProcessLanguages = []string{"zh", "jp", "en", "ru"}

// TranslateProcess godoc
// @Summary TranslateProcess
// @Description Sort alphabetically.
// @Tags translateProcess
// @Accept application/json
// @Produce json
// @Param language query string true "zh,jp,en,ru"
// @Success 0 {object} res.Result[res.TranslateProcessResponse] "success"
// @Router /api/v1/translateProcess/{language} [post]
func (c *TranslateProcess) TranslateProcess(ctx *gin.Context) {

	language := ctx.Param("language")
	if language == "" || !isValidLanguage(language, translateProcessLanguages) {
		language = "en"
	}
	//var data req.Characters
	data, err := request.BodyParse[req.TranslateProcessParams](ctx)
	if err != nil {
		response.Error(ctx, err)
		return
	}

	apiCtx := apicontext.NewApiContext(ctx)
	data.Language = language
	if err, r := c.TranslateProcessService.Process(apiCtx, data); err != nil {
		response.LogError(log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId()), err, "[TranslateProcess] failed, language=%s", language)
		response.Error(ctx, err)
	} else {
		response.Success(ctx, r, 0, "")
	}
}

// isValidLanguage checks if the given language is in the list of valid languages.
func isValidLanguage(lang string, validLanguages []string) bool {
	for _, validLang := range validLanguages {
		if lang == validLang {
			return true
		}
	}
	return false
}
