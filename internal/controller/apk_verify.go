package controller

import (
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/service"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/request"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
)

// ApkVerifyController is mounted on three route groups, sharing the same Verify handler and service:
//   - api-v1 (EncryptMiddleware, hybrid): /api/v1/lease/lookup
//   - api-catalog-v1 (EncryptMiddleware, pure NIP-44): /api/v1/catalog/resolve (North America SDK)
//   - internal-v1 (no encryption): /api/v1/internal/lease/lookup
//
// Paths use obscurity naming and do not reveal the APK verification purpose, reducing the attack surface for opportunistic scanning.
// Integrator documentation must state the path explicitly; an attacker can still get it by decompiling the Android App, but random-scan attacks are blocked.
type ApkVerifyController struct {
	fx.In

	ApkVerifyService *service.ApkVerifyService
	ClientRoute      *gin.RouterGroup `name:"api-v1"`
	CatalogRoute     *gin.RouterGroup `name:"api-catalog-v1"`
	InternalRoute    *gin.RouterGroup `name:"internal-v1"`
}

func RegisterApkVerify(c ApkVerifyController) {
	// Client entry (EncryptMiddleware, hybrid): /api/v1/lease/lookup
	c.ClientRoute.Group("lease").POST("/lookup", c.Verify)
	// Internal entry (no encryption): /api/v1/internal/lease/lookup
	c.InternalRoute.Group("lease").POST("/lookup", c.Verify)
	// North America SDK entry (EncryptMiddleware, pure NIP-44): /api/v1/catalog/resolve; reuses the same Verify
	c.CatalogRoute.POST("/resolve", c.Verify)
}

// Verify godoc
// @Summary  Verify the authenticity of a signed APK
// @Description The caller sends the Android package name plus the SHA256 of the X.509 signing certificate, and may optionally send the SHA256 of the APK file for an extra check.
// @Description On a hit it returns package_name; on a miss, or when hash is sent but does not match, it uniformly returns 6505 (anti-probing).
// @Description
// @Description Request body fields:
// @Description   - package_name (string, required): Android application package name. Use the value the client obtains at runtime from
// @Description     Context.getPackageName(); no need to hard-code it. The signing service
// @Description     writes two verification records per APK, so both installation sources hit:
// @Description       · Re-signed package (rotated through the signing service): getPackageName() = randomized package name (e.g. abc.def.ghi_timestamp);
// @Description       · Original package (distributed without re-signing): getPackageName() = original package name (e.g. com.bW9zYXZpMTYy.android).
// @Description     Identity is guaranteed by cert_sha256 (only the official private key can produce it); package_name is only part of the composite key.
// @Description   - cert_sha256 (string, required): SHA256 of the X.509 signing certificate, hex-encoded, 64 characters,
// @Description     case-insensitive. Obtain it with `apksigner verify --print-certs` or Android
// @Description     `PackageManager.signingInfo`.
// @Description   - hash (string, optional): SHA256 of the APK file, hex-encoded, 64 characters, case-insensitive.
// @Description     If sent, it is compared with apk_sha256 in the record; if not sent, a match on (pkg, cert_sha256) is enough.
// @Description     Computing the APK file sha256 is slow on Android clients (50MB+), so it is recommended to omit it by default and
// @Description     send it only when stricter precision is needed.
// @Description
// @Description Response:
// @Description   Hit (code=0): data contains only package_name, serving as the "verification passed" receipt.
// @Description                  Metadata held by the server (apk_sha256 / apk_filename / signed_at /
// @Description                  cert_filename / size, etc.) is not exposed; the client only needs to know pass / fail.
// @Description   Miss (code=6505): data=null, msg="apk record not found".
// @Tags apk
// @Accept json
// @Produce json
// @Param body body req.VerifyApkParams true "Request body"
// @Success 200 {object} service.VerifyResponse
// @Failure 6502 {object} xerror.Error "apk query failure (Redis query failed)"
// @Failure 6503 {object} xerror.Error "apk meta parse failure (corrupted JSON in Redis)"
// @Failure 6505 {object} xerror.Error "apk record not found (no hit, or cert_sha256 does not match)"
// @Router /api/v1/lease/lookup [post]
// @Router /api/v1/internal/lease/lookup [post]
// @Router /api/v1/catalog/resolve [post]
func (c *ApkVerifyController) Verify(ctx *gin.Context) {
	params, err := request.BodyParse[req.VerifyApkParams](ctx)
	if err != nil {
		requestLogger(ctx).Debugf("[ApkVerify] invalid body: %v", err)
		response.Error(ctx, err)
		return
	}

	// Use ApiContext rather than a bare context: the service-side miss log must carry the trace id and the caller source
	// (entry path / IP / UA), so that probing by counterfeit packages can be traced afterwards.
	apiCtx := apicontext.NewApiContext(ctx)

	rec, err := c.ApkVerifyService.Verify(apiCtx, params.PackageName, params.CertSha256, params.Hash)
	if err != nil {
		response.LogError(log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId()), err, "[ApkVerify] verify failed, pkg=%q", params.PackageName)
		response.Error(ctx, err)
		return
	}

	response.Success(ctx, service.VerifyResponse{PackageName: rec.PackageName}, 0, "success")
}
