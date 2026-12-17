package controller

import (
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/logmask"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/service"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/request"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
)

type Discover struct {
	fx.In

	DiscoverService *service.DiscoverService
	Route           *gin.RouterGroup `name:"api-v1"`
}

func RegisterDiscover(c Discover) {
	c.Route.GET("/discover", c.Discover)
	c.Route.GET("/cryptoFinance", c.CryptoFinance)
}

func (c *Discover) Discover(ctx *gin.Context) {
	response.Success(ctx, make([]res.GetDiscoverResponse, 0), 0, "success")
}

func (c *Discover) CryptoFinance(ctx *gin.Context) {
	userAgent := ctx.GetHeader("User-Agent")
	pubkey := ctx.GetHeader("pubkey")
	uaInfo, _ := request.ParseUserAgent(userAgent) // never returns an error: unknown parts stay empty

	// Determine language code
	lang := "en" // default to English
	if uaInfo.Language == "zh-Hans" || uaInfo.Language == "zh-Hant" || uaInfo.Language == "zh" {
		lang = "zh"
	} else if uaInfo.Language == "ja" || uaInfo.Language == "jp" {
		lang = "jp"
	} else if uaInfo.Language == "ru" {
		lang = "ru"
	}

	// Get discover items from service
	list, err := c.DiscoverService.GetActiveItems(ctx, lang)
	if err != nil {
		response.LogError(requestLogger(ctx), err, "[CryptoFinance][GET_ITEMS_ERROR] pubkey=%s lang=%s", logmask.Pubkey(pubkey), lang)
		response.Error(ctx, err)
		return
	}

	response.Success(ctx, list, 0, "success")
}
