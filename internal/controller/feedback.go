package controller

import (
	"encoding/json"
	"strings"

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
	"github.com/nbd-wtf/go-nostr/nip19"
	"go.uber.org/fx"
)

type Feedback struct {
	fx.In

	FeedbackService *service.FeedbackService
	Config          config.Env
	Route           *gin.RouterGroup `name:"api-v1"`
}

func RegisterFeedback(c Feedback) {
	u := c.Route.Group("feedback")

	u.POST("", c.Save)
}

// Save godoc
// @Summary Submit feedback to the server
// @Description Submit feedback to the server
// @Tags feedback
// @Accept json
// @Produce json
// @Param pubkey header string true "Public Key"
// @Param WithdrawalValidate body req.PostFeedbackParams false "Transaction type"
// @Success 0 ""
// @Failure 4801 {object} xerror.Error "Feedback save failure"
// @Failure 4802 {object} xerror.Error "Content is required"
// @Failure 4803 {object} xerror.Error "Feedback is limited"
// @Failure 4804 {object} xerror.Error "Feedback limit query failure"
// @Router /api/v1/feedback [post]
func (c *Feedback) Save(ctx *gin.Context) {
	apiCtx := apicontext.NewApiContext(ctx)
	logger := log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId())

	data, err := request.BodyParse[req.PostFeedbackParams](ctx)
	if err != nil {
		logger.Debugf("[FEEDBACK_ENTRY][INVALID_BODY] path=%s err=%v", ctx.Request.URL.Path, err)
		response.Error(ctx, err)
		return
	}

	if strings.TrimSpace(data.Content) == "" {
		logger.Debugf("[FEEDBACK_ENTRY][EMPTY_CONTENT] pubkey=%s", logmask.Pubkey(ctx.GetHeader("pubkey")))
		response.Error(ctx, xerror.InvalidFeedbackContentError)
		return
	}

	userAgent := ctx.GetHeader("User-Agent")
	extra := map[string]interface{}{}
	extraString := ""
	pubkey := ctx.GetHeader("pubkey")
	// The Timestamp in the client request header is for reference only and is kept in extra.create_at (same name as before); the official time created_at is decided by the server
	clientTimestamp := ctx.GetHeader("Timestamp")
	deviceID := ctx.GetHeader("Device-ID")

	logger.Debugf("[FEEDBACK_ENTRY][RECEIVED] pubkey=%s device_id=%s", logmask.Pubkey(pubkey), logmask.Pubkey(deviceID))

	if userAgent != "" {
		uaInfo, _ := request.ParseUserAgent(userAgent) // never returns an error: unknown parts stay empty
		npub, err := nip19.EncodePublicKey(pubkey)
		if err != nil {
			logger.Debugf("[FEEDBACK_ENTRY][NPUB_ENCODE_ERROR] pubkey=%s is not a valid public key, npub left empty: %v", logmask.Pubkey(pubkey), err)
		}

		extra["os_name"] = uaInfo.OS
		extra["device_name"] = uaInfo.Device
		extra["os_version"] = uaInfo.OSVersion
		extra["app_version"] = uaInfo.Version
		extra["build"] = uaInfo.Build
		extra["resolution"] = uaInfo.Resolution
		extra["env"] = uaInfo.Env
		extra["pubkey"] = pubkey
		extra["npubPubkey"] = npub
		extra["create_at"] = clientTimestamp
		extra["device_id"] = deviceID

		extraJSON, err := json.Marshal(extra)
		if err != nil {
			logger.Errorf("[FEEDBACK_ENTRY][EXTRA_JSON_ERROR] pubkey=%s err=%v", logmask.Pubkey(pubkey), err)
			return
		}
		extraString = string(extraJSON)
	}

	// The feedback time is decided by the server; the Timestamp in the request header is no longer passed
	if err := c.FeedbackService.Save(apiCtx, data, extraString, pubkey); err != nil {
		response.LogError(logger, err, "[FEEDBACK_ENTRY][SAVE_FAILED] pubkey=%s", logmask.Pubkey(pubkey))
		response.Error(ctx, err)
	} else {
		logger.Infof("[FEEDBACK_ENTRY][SAVE_SUCCESS] pubkey=%s content=%d bytes", logmask.Pubkey(pubkey), len(data.Content))
		response.Success(ctx, "", 0, "")
	}
}
