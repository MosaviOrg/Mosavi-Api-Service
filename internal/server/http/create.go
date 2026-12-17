package http

import (
	"github.com/MosaviOrg/Mosavi-Api-Service/docs"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/server/http/middlewares"
	"github.com/gin-contrib/cors"
	"github.com/gin-contrib/gzip"
	"github.com/gin-contrib/requestid"
	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"net/http"
	"time"
)

//		@title			Mosavi API
//		@version		1.0
//		@description	HTTP API of Mosavi-Api-Service (user profile, chat inbox / message sync, disappearing messages, proxies to the channel service).
//		@contact.name	Mosavi
//		@contact.url	https://github.com/MosaviOrg/Mosavi-Api-Service
//		@license.name	AGPL-3.0
//		@license.url	https://www.gnu.org/licenses/agpl-3.0.html
//		@host			api.example.com
//		@BasePath 		/
//		@securityDefinitions.apikey ApiKeyAuth
//	 	@in header
//		@name Authorization
func Create(config config.Env) *gin.Engine {
	corsConfig := cors.New(cors.Config{
		AllowOrigins:     []string{"*"},
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Authorization", "Origin", "Content-Type", "Accept", "Pubkey", "X-Custom-Header", "x-content-ek"},
		ExposeHeaders:    []string{"Content-Length", "x-content-ek"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	})

	gin.SetMode(config.Basic.Env)
	// gin.Default() would install gin.Logger() (prints the client IP and the query string) and gin.Recovery()
	// (dumps the request headers). Use a recovery handler that logs only the panic value and the stack;
	// requests are logged by middlewares.Logger.
	engine := gin.New()
	engine.Use(gin.CustomRecoveryWithWriter(nil, recoverPanic))
	engine.Use(middlewares.Logger())
	engine.Use(corsConfig)
	engine.Use(requestid.New())
	engine.Use(middlewares.SkipGzipForEncrypt(
		[]string{"/api/v1/group/bot"}, // not encrypted: keep gzip
		[]string{"/api/v1/catalog/"},  // unconditionally encrypted (pure NIP-44) group: always skip gzip, consistent with the groups.go wiring (with a trailing slash, matching only sub-paths inside the group)
	))
	engine.Use(gzip.Gzip(gzip.DefaultCompression))

	docs.SwaggerInfo.Host = config.Basic.HttpAddress
	engine.GET("/swagger/api/v1/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	engine.GET("/health", func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})
	return engine
}

// recoverPanic is the gin recovery handler: it logs the panic value with the stack and the trace ids of the request,
// and answers 500. The process keeps serving.
func recoverPanic(c *gin.Context, recovered interface{}) {
	log.Recovered(log.WithTraceIds(apicontext.TraceIdsFromGin(c)), "HTTP handler "+c.Request.Method+" "+c.FullPath(), recovered)
	c.AbortWithStatus(http.StatusInternalServerError)
}
