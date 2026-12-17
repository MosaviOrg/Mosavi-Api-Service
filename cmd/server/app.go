package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/app"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
)

func Run() {
	app.NewServer(fx.Invoke(run)).Run()
}

func run(lc fx.Lifecycle, app *gin.Engine, config config.Env) {
	srv := &http.Server{
		Addr:    config.Basic.HttpAddress,
		Handler: app,
	}
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			go func() {
				log.Infof("HTTP server listening, addr=%s env=%s", srv.Addr, config.Basic.Env)
				if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
					log.Fatalf("HTTP server failed, addr=%s: %v", srv.Addr, err)
				}
				log.Info("HTTP server stopped")
			}()
			return nil
		},
		OnStop: func(ctx context.Context) error {
			log.Info("gracefully shutting down server")
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := srv.Shutdown(ctx); err != nil {
				log.Errorf("graceful server shutdown failed: %v", err)
				return err
			}
			log.Info("graceful server shut down completed")
			return nil
		},
	})
}
