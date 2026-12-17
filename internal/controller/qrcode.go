package controller

import (
	"regexp"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/service"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/request"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
)

// schemeMaxLen is the upper limit of the scheme length, aligned with the MaxLen(128) of the apk_verify.scheme column.
const schemeMaxLen = 128

// schemePattern validates the legal format of a URI scheme (RFC3986): starts with a letter, followed by letters / digits / `+` / `.` / `-`.
// Consistent with the upstream contract pattern; used to distinguish "invalid format (4602)" from "unrecognized (6506)".
var schemePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*$`)

// QrcodeController provides the QR-code related endpoints, mounted on the api-v1 encrypted group.
type QrcodeController struct {
	fx.In

	QrcodeService *service.QrcodeService
	Route         *gin.RouterGroup `name:"api-v1"`
}

func RegisterQrcode(c QrcodeController) {
	c.Route.Group("qrcode").POST("/preview", c.Preview)
}

// Preview godoc
// @Summary  QR code scheme validity check
// @Description When the in-app QR scan local allow-list cannot recognize a scheme, report that scheme for a server-side fallback check.
// @Description It only checks whether the scheme is a valid Mosavi App own-protocol scheme; it does not parse the QR business type
// @Description and returns no business metadata such as group / channel.
// @Description
// @Description Request body fields:
// @Description   - scheme (string, required): the protocol scheme in the QR code (e.g. for `potato://channel?...`
// @Description     report only `potato`, without `://`, path or query). The format must match `^[A-Za-z][A-Za-z0-9+.-]*$`,
// @Description     length 1-128; case-insensitive (the server lowercases it before checking the allow-list).
// @Description
// @Description Response:
// @Description   Valid (code=0): data=null, msg="success".
// @Description   Unrecognized / not supported yet (code=6506): data=null.
// @Tags qrcode
// @Accept json
// @Produce json
// @Param body body req.PreviewQRCodeParams true "Request body"
// @Success 200 {object} res.ResultSuccess "Valid scheme; code=0, data=null"
// @Failure 4601 {object} xerror.Error "scheme missing / empty"
// @Failure 4602 {object} xerror.Error "scheme too long / invalid format"
// @Failure 6502 {object} xerror.Error "Allow-list query failed"
// @Failure 6506 {object} xerror.Error "scheme unrecognized / not supported yet"
// @Router /api/v1/qrcode/preview [post]
func (c *QrcodeController) Preview(ctx *gin.Context) {
	params, err := request.BodyParse[req.PreviewQRCodeParams](ctx)
	if err != nil {
		response.Error(ctx, err) // missing / empty -> 4601
		return
	}

	// Manual length / format validation: distinguishes "invalid format (4602)" from "unrecognized (6506)".
	if len(params.Scheme) > schemeMaxLen || !schemePattern.MatchString(params.Scheme) {
		response.Error(ctx, xerror.RequestParamsValidateError) // 4602
		return
	}

	if err := c.QrcodeService.ValidateScheme(ctx.Request.Context(), params.Scheme); err != nil {
		response.LogError(requestLogger(ctx), err, "[Qrcode] validate scheme failed, scheme=%q", params.Scheme)
		response.Error(ctx, err) // 6506 / 6502
		return
	}

	response.Success[any](ctx, nil, 0, "success")
}
