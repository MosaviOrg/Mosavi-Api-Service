package controller

import (
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/service"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
)

type RelayUserStatsController struct {
	fx.In

	RelayUserStatsService *service.RelayUserStatsService
	Route                 *gin.RouterGroup `name:"cms-internal-v1"`
}

func RegisterRelayUserStats(c RelayUserStatsController) {
	c.Route.GET("/stats", c.GetRelayUserStats)
}

// GetRelayUserStats godoc
// @Summary Get relay based user statistics
// @Description Returns total users and new users based on relay events
// @Tags stats
// @Produce json
// @Param date query string false "Date in YYYY-MM-DD, defaults to yesterday in configured timezone"
// @Success 200 {object} res.Result[res.RelayUserStatsResponse]
// @Failure 6101 {object} xerror.Error "Failed to query relay user stats"
// @Failure 6102 {object} xerror.Error "Failed to query relay user count from relays"
// @Router /internal/v1/stats [get]
func (c *RelayUserStatsController) GetRelayUserStats(ctx *gin.Context) {
	apiCtx := apicontext.NewApiContext(ctx)

	dateStr := ctx.Query("date")

	stats, err := c.RelayUserStatsService.GetRelayUserStats(apiCtx, dateStr)
	if err != nil {
		// Ensure xerror is referenced in this layer.
		_ = xerror.RelayUserStatQueryFailure
		response.LogError(log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId()), err, "[RELAY_USER_STATS] get stats failed, date=%q", dateStr)
		response.Error(ctx, err)
		return
	}

	resData := res.RelayUserStatsResponse{
		BaseDate:                        stats.BaseDate,
		TotalUsers:                      stats.TotalUsers,
		NewUsers:                        stats.NewUsers,
		DailyActiveUsers:                stats.DailyActiveUsers,
		TotalUsersIOS:                   stats.TotalUsersIOS,
		NewUsersIOS:                     stats.NewUsersIOS,
		DailyActiveUsersIOS:             stats.DailyActiveUsersIOS,
		TotalUsersAndroid:               stats.TotalUsersAndroid,
		NewUsersAndroid:                 stats.NewUsersAndroid,
		DailyActiveUsersAndroid:         stats.DailyActiveUsersAndroid,
		ComparisonData:                  toRelayUserStatsComparison(stats.ComparisonData),
		WeeklyActiveUsers:               toWeeklyActiveUsers(stats.WeeklyActiveUsers),
		MonthlyActiveUsers:              toMonthlyActiveUsers(stats.MonthlyActiveUsers),
		CountlyNewUsersIOSBefore1_8:     stats.CountlyNewUsersIOSBefore1_8,
		CountlyNewUsersAndroidBefore1_8: stats.CountlyNewUsersAndroidBefore1_8,
		CountlyNewUsersIOSSince1_8:      stats.CountlyNewUsersIOSSince1_8,
		CountlyNewUsersAndroidSince1_8:  stats.CountlyNewUsersAndroidSince1_8,
		PostHogNewUsersIOS:              stats.PostHogNewUsersIOS,
		PostHogNewUsersAndroid:          stats.PostHogNewUsersAndroid,
		PostHogNewUsersAndroidOverseas:  stats.PostHogNewUsersAndroidOverseas,
		PostHogNewUsersAndroidDomestic:  stats.PostHogNewUsersAndroidDomestic,
		PostHogNewUsersIOSDomestic:      stats.PostHogNewUsersIOSDomestic,
		PostHogNewUsersIOSOverseas:      stats.PostHogNewUsersIOSOverseas,
		DauDomestic:                     stats.DauDomestic,
		DauOverseas:                     stats.DauOverseas,
		DauIOSDomestic:                  stats.DauIOSDomestic,
		DauIOSOverseas:                  stats.DauIOSOverseas,
		DauAndroidDomestic:              stats.DauAndroidDomestic,
		DauAndroidOverseas:              stats.DauAndroidOverseas,
		DauAndroidCNAPK:                 stats.DauAndroidCNAPK,
		DauAndroidGPCN:                  stats.DauAndroidGPCN,
	}

	response.Success(ctx, resData, 0, "getRelayUserStatsSuccess")
}

func toRelayUserStatsComparison(items []service.RelayUserStatsComparison) []res.RelayUserStatsComparison {
	if len(items) == 0 {
		return nil
	}
	out := make([]res.RelayUserStatsComparison, 0, len(items))
	for _, item := range items {
		out = append(out, res.RelayUserStatsComparison{
			Date:                    item.Date,
			DailyActiveUsersIOS:     item.DailyActiveUsersIOS,
			DailyActiveUsersAndroid: item.DailyActiveUsersAndroid,
			DailyActiveUsers:        item.DailyActiveUsers,
			NewUsers:                item.NewUsers,
		})
	}
	return out
}

func toWeeklyActiveUsers(items []service.WeeklyActiveUsers) []res.WeeklyActiveUsersItem {
	if len(items) == 0 {
		return nil
	}
	out := make([]res.WeeklyActiveUsersItem, 0, len(items))
	for _, item := range items {
		out = append(out, res.WeeklyActiveUsersItem{
			WeekStart:  item.WeekStart,
			WeekEnd:    item.WeekEnd,
			WAU:        item.WAU,
			WAUIOS:     item.WAUIOS,
			WAUAndroid: item.WAUAndroid,
		})
	}
	return out
}

func toMonthlyActiveUsers(items []service.MonthlyActiveUsers) []res.MonthlyActiveUsersItem {
	if len(items) == 0 {
		return nil
	}
	out := make([]res.MonthlyActiveUsersItem, 0, len(items))
	for _, item := range items {
		out = append(out, res.MonthlyActiveUsersItem{
			Month:      item.Month,
			MAU:        item.MAU,
			MAUIOS:     item.MAUIOS,
			MAUAndroid: item.MAUAndroid,
		})
	}
	return out
}
