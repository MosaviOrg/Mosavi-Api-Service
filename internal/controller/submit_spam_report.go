package controller

import (
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	_ "github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/logmask"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/service"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/request"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
)

type SubmitSpamReport struct {
	fx.In

	ReportService *service.SubmitSpamReportService
	Config        config.Env
	Route         *gin.RouterGroup `name:"api-v1"`
}

func RegisterSubmitSpamReport(c SubmitSpamReport) {
	u := c.Route.Group("submitSpamReport")

	u.POST("", c.Save)
}

// Save godoc
// @Summary Submit feedback to the server
// @Description Submit feedback to the server
// @Tags feedback
// @Accept json
// @Produce json
// @Param pubkey header string true "Public Key"
// @Param WithdrawalValidate body req.PostSubmitSpamReportParams false "Transaction type"
// @Success 0 ""
// @Router /api/v1/submitSpamReport [post]
func (c *SubmitSpamReport) Save(ctx *gin.Context) {
	data, err := request.BodyParse[req.PostSubmitSpamReportParams](ctx)
	if err != nil {
		response.Error(ctx, err)
		return
	}
	pubkey := ctx.GetHeader("pubkey")
	apiCtx := apicontext.NewApiContext(ctx)
	// The report time is decided by the server; the Timestamp in the request header is no longer passed
	if err := c.ReportService.Save(apiCtx, data, pubkey); err != nil {
		response.LogError(log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId()), err, "[SubmitSpamReport] save failed, pubkey=%s", logmask.Pubkey(pubkey))
		response.Error(ctx, err)
	} else {
		response.Success(ctx, "", 0, "")
	}
}
