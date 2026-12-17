package app

import (
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/controller"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/cron"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/server"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/service"
	"go.uber.org/fx"
)

// NewServer builds the fx App of the HTTP server process (resident mode).
// It wires all modules: infra + repo + service + controller + server + in-process cron.
func NewServer(additionalOpts ...fx.Option) *fx.App {
	envConfig := config.NewEnv()
	baseOpts := []fx.Option{
		fx.WithLogger(log.FxLogger), // fx events at DEBUG (failures ERROR) through the service logger
		fx.Supply(envConfig),
		infra.Module(),
		controller.Module(),
		repo.Module(),
		service.Module(),
		server.Module(),
		cron.Module(), // in-process tickers (RelayUserStats / HourlyUserFirstSeen / GatewayStatsRetention)
	}

	return fx.New(append(baseOpts, additionalOpts...)...)
}

// NewCron builds the fx App of the one-off cron job process (launched by a container task / function).
//
// Differences from NewServer:
//   - server.Module / controller.Module are not wired -> no gin engine is created and no HTTP routes are registered
//   - cron.Module is not wired -> no in-process ticker is started (so short-lived runs do not start a 1h timer)
//   - the infra / repo / service layers are wired as usual, so a job can call methods on service.Cron directly
//
// After wiring, it runs a.Start() -> fx.Invoke triggers the job -> a.Stop() -> exit.
func NewCron(additionalOpts ...fx.Option) *fx.App {
	envConfig := config.NewEnv()
	baseOpts := []fx.Option{
		fx.WithLogger(log.FxLogger), // fx events at DEBUG (failures ERROR) through the service logger
		fx.Supply(envConfig),
		infra.Module(),
		repo.Module(),
		service.Module(),
	}

	return fx.New(append(baseOpts, additionalOpts...)...)
}
