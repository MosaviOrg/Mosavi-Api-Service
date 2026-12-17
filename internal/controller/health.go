package controller

import (
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/service"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
)

type Health struct {
	fx.In

	HealthService *service.Health
	Route         *gin.RouterGroup `name:"api-v1"`
}

func RegisterHealth(c Health) {
	c.Route.GET("/health", c.Health)
}

func (c *Health) Health(ctx *gin.Context) {
	apiCtx := apicontext.NewApiContext(ctx)
	logger := log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId())

	if r, err := c.HealthService.HealthCheck(apiCtx); err != nil {
		response.LogError(logger, err, "health check failed")
		response.Error(ctx, err)
	} else {
		response.Success(ctx, r, 0, "success")
	}
}
