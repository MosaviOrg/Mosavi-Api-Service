package controller

import (
	_ "github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/channel"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/service"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
)

// ChannelProxyController is a thin proxy (ApiV1 encrypted group, header pubkey): decrypt -> call the channel service internal API -> pass the raw response through.
//   - GET /api/v1/me/channels      -> channel GET /internal/v1/me/channels
//   - GET /api/v1/links/preview    -> channel GET /internal/v1/links/preview (routed by linkCode prefix)
//   - GET /api/v1/search           -> channel GET /internal/v1/search
//   - GET /api/v1/search/channels  -> channel GET /internal/v1/search/channels
type ChannelProxyController struct {
	fx.In

	ChannelProxyService *service.ChannelProxyService
	Route               *gin.RouterGroup `name:"api-v1"`
}

func RegisterChannelProxy(c ChannelProxyController) {
	c.Route.GET("me/channels", c.MyChannelList)
	c.Route.GET("links/preview", c.LinkPreview)
	c.Route.GET("search", c.SearchChannels)
	c.Route.GET("search/channels", c.SearchUnjoinedChannels)
}

// passthrough: front / transport errors -> response.Error (logged once here, at the level of the error class);
// otherwise the upstream code/msg/data are passed through unchanged.
func passthrough(ctx *gin.Context, apiCtx *apicontext.ApiContext, op string, env *channel.Envelope, err error) {
	if err != nil {
		response.LogError(log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId()), err, "[CHANNEL_PROXY] %s failed", op)
		response.Error(ctx, err)
		return
	}
	response.Success(ctx, env.Data, env.Code, env.Msg)
}

// MyChannelList my channel list (thin proxy)
// @Summary Fetch my channel list
// @Description Decrypt, call the channel service GET /internal/v1/me/channels, and pass the raw response through. Incrementally syncs "all channels I belong to + my state in each channel"; since omitted or 0 returns the full set. The business logic (delta / state / merge sorting / name filling) is implemented on the channel side and is not repeated in this layer. The response data structure is the one returned by the channel service (Mosavi-Channel-Service).
// @Tags channel-proxy
// @Produce json
// @Param pubkey header string true "Caller public key"
// @Param since query int64 false "13-digit milliseconds; last sync timestamp, omitted or 0 returns the full set"
// @Param page query int false "Page number, starting from 1 (default 1)"
// @Param pageSize query int false "Items per page (default 20, max 1000)"
// @Success 200 {object} res.Result[any] "Success; data is the channel service's my-channel list, passed through"
// @Failure 4604 {object} xerror.Error "Missing pubkey header"
// @Failure 6621 {object} xerror.Error "Channel internal service unreachable / timed out / failed"
// @Router /api/v1/me/channels [get]
func (c *ChannelProxyController) MyChannelList(ctx *gin.Context) {
	apiCtx := apicontext.NewApiContext(ctx)
	pubkey := ctx.GetHeader("pubkey")
	if pubkey == "" {
		response.Error(ctx, xerror.InvalidRequestHeaderError) // 4604
		return
	}
	env, err := c.ChannelProxyService.MyChannelList(apiCtx, pubkey, ctx.Query("since"), ctx.Query("page"), ctx.Query("pageSize"))
	passthrough(ctx, apiCtx, "my channel list", env, err)
}

// LinkPreview invite link preview (routed by linkCode prefix)
// @Summary Invite link preview (shared by channels / groups)
// @Description Check that the pubkey header exists (it is not forwarded to the channel service), then route by linkCode prefix; ch_ calls the channel service GET /internal/v1/links/preview; gr_ is not supported yet (reserved); any other prefix is invalid. The response data structure is the one returned by the channel service.
// @Tags channel-proxy
// @Produce json
// @Param pubkey header string true "Caller public key (only existence is checked, not forwarded to the channel service)"
// @Param linkCode query string true "Invite code (ch_ channel / gr_ group)"
// @Success 200 {object} res.Result[any] "Success; data is the channel service's link preview, passed through"
// @Failure 4604 {object} xerror.Error "Missing pubkey header"
// @Failure 4601 {object} xerror.Error "Missing linkCode"
// @Failure 6622 {object} xerror.Error "Invalid linkCode prefix (neither ch_ nor gr_)"
// @Failure 6623 {object} xerror.Error "gr_ group preview is not supported yet"
// @Failure 6621 {object} xerror.Error "Channel internal service unreachable / timed out / failed"
// @Router /api/v1/links/preview [get]
func (c *ChannelProxyController) LinkPreview(ctx *gin.Context) {
	apiCtx := apicontext.NewApiContext(ctx)
	// Keep the pubkey header existence check (the endpoint requires login), but do not forward it to the channel service.
	if ctx.GetHeader("pubkey") == "" {
		response.Error(ctx, xerror.InvalidRequestHeaderError) // 4604
		return
	}
	linkCode := ctx.Query("linkCode")
	if linkCode == "" {
		response.Error(ctx, xerror.RequestParamsFormatError) // 4601
		return
	}
	env, err := c.ChannelProxyService.LinkPreview(apiCtx, linkCode)
	passthrough(ctx, apiCtx, "link preview", env, err)
}

// SearchChannels aggregated search - first screen of unjoined channels (thin proxy)
// @Summary Aggregated search (first screen of unjoined channels)
// @Description Decrypt, call the channel service GET /internal/v1/search, and pass the raw response through. The first screen always uses page 1; continued loading goes through /api/v1/search/channels. The response data structure is the one returned by the channel service.
// @Tags channel-proxy
// @Produce json
// @Param pubkey header string true "Caller public key"
// @Param keyword query string true "Search keyword"
// @Param page query int false "Page number (always 1 for the first screen)"
// @Param pageSize query int false "Items per page (default 20, max 100)"
// @Success 200 {object} res.Result[any] "Success; data is the channel service's search result, passed through"
// @Failure 4604 {object} xerror.Error "Missing pubkey header"
// @Failure 4601 {object} xerror.Error "Missing keyword"
// @Failure 6621 {object} xerror.Error "Channel internal service unreachable / timed out / failed"
// @Router /api/v1/search [get]
func (c *ChannelProxyController) SearchChannels(ctx *gin.Context) {
	apiCtx := apicontext.NewApiContext(ctx)
	pubkey := ctx.GetHeader("pubkey")
	if pubkey == "" {
		response.Error(ctx, xerror.InvalidRequestHeaderError) // 4604
		return
	}
	keyword := ctx.Query("keyword")
	if keyword == "" {
		response.Error(ctx, xerror.RequestParamsFormatError) // 4601
		return
	}
	env, err := c.ChannelProxyService.SearchChannels(apiCtx, pubkey, keyword, ctx.Query("page"), ctx.Query("pageSize"))
	passthrough(ctx, apiCtx, "search channels", env, err)
}

// SearchUnjoinedChannels search unjoined channels - continued loading (thin proxy)
// @Summary Search unjoined channels (continued loading, load more)
// @Description Decrypt, call the channel service GET /internal/v1/search/channels, and pass the raw response through. Continued loading (page>=2); the first screen, page=1, goes through /api/v1/search. The response data structure is the one returned by the channel service.
// @Tags channel-proxy
// @Produce json
// @Param pubkey header string true "Caller public key"
// @Param keyword query string true "Search keyword"
// @Param scope query string false "Scope (unjoined)"
// @Param page query int false "Page number (continued loading, >=2)"
// @Param pageSize query int false "Items per page"
// @Success 200 {object} res.Result[any] "Success; data is the channel service's search result, passed through"
// @Failure 4604 {object} xerror.Error "Missing pubkey header"
// @Failure 4601 {object} xerror.Error "Missing keyword"
// @Failure 6621 {object} xerror.Error "Channel internal service unreachable / timed out / failed"
// @Router /api/v1/search/channels [get]
func (c *ChannelProxyController) SearchUnjoinedChannels(ctx *gin.Context) {
	apiCtx := apicontext.NewApiContext(ctx)
	pubkey := ctx.GetHeader("pubkey")
	if pubkey == "" {
		response.Error(ctx, xerror.InvalidRequestHeaderError) // 4604
		return
	}
	keyword := ctx.Query("keyword")
	if keyword == "" {
		response.Error(ctx, xerror.RequestParamsFormatError) // 4601
		return
	}
	env, err := c.ChannelProxyService.SearchUnjoinedChannels(apiCtx, pubkey, keyword, ctx.Query("scope"), ctx.Query("page"), ctx.Query("pageSize"))
	passthrough(ctx, apiCtx, "search unjoined channels", env, err)
}
