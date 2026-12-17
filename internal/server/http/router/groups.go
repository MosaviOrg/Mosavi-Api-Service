package router

import (
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/server/http/middlewares"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
)

type RouteGroups struct {
	fx.Out

	ApiV1         *gin.RouterGroup `name:"api-v1"`
	ApiGroupV1    *gin.RouterGroup `name:"api-group-v1"`
	ApiCatalogV1  *gin.RouterGroup `name:"api-catalog-v1"`
	InternalV1    *gin.RouterGroup `name:"internal-v1"`
	CMSInternalV1 *gin.RouterGroup `name:"cms-internal-v1"`
}

func CreateGroups(engine *gin.Engine, cfg config.Env) RouteGroups {
	apiV1 := engine.Group("/api/v1")
	apiGroupV1 := engine.Group("/api/v1/group")
	// Standalone group: independent of the /api/v1 middleware chain, with the body using pure NIP-44
	apiCatalogV1 := engine.Group("/api/v1/catalog")

	// Paths that do not need encryption (path suffixes relative to the full path of each group)
	encryptSkipPaths := []string{
		"/api/v1/group/bot",
	}

	if cfg.Basic.MosaviServiceNsec != "" {
		encryptMw := middlewares.EncryptMiddleware(cfg.Basic.MosaviServiceNsec, encryptSkipPaths, false)
		apiV1.Use(encryptMw)
		apiGroupV1.Use(encryptMw)
		apiCatalogV1.Use(middlewares.EncryptMiddleware(cfg.Basic.MosaviServiceNsec, nil, true)) // pure NIP-44
	} else {
		log.Warn("[Router] MosaviServiceNsec is not configured, the encryption middleware is not enabled")
	}

	return RouteGroups{
		ApiV1:         apiV1,
		ApiGroupV1:    apiGroupV1,
		ApiCatalogV1:  apiCatalogV1,
		InternalV1:    engine.Group("/api/v1/internal"),
		CMSInternalV1: engine.Group("/internal/v1"),
	}
}
