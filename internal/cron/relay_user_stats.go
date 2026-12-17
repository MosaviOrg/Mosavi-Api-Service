package cron

import (
	"context"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/service"
	"go.uber.org/fx"
)

type RelayUserStatsCron struct {
	fx.In

	Lifecycle fx.Lifecycle
	Service   *service.RelayUserStatsService
	Config    config.Env
}

func RegisterRelayUserStatsCron(c RelayUserStatsCron) {
	var cancel context.CancelFunc

	c.Lifecycle.Append(fx.Hook{
		OnStart: func(context.Context) error {
			ctx, cancelFunc := context.WithCancel(context.Background())
			cancel = cancelFunc

			go func() {
				// Wait a bit to ensure HourlyUserFirstSeenCron starts first
				time.Sleep(5 * time.Second)

				runTick("[RelayUserStatsCron]", "startup refresh", func() error {
					return c.Service.RefreshDailyRelayUserStats(apicontext.New())
				})

				for {
					next := nextDailyRun(c.Config.Sql.Timezone)
					timer := time.NewTimer(time.Until(next))
					select {
					case <-timer.C:
						runTick("[RelayUserStatsCron]", "scheduled refresh", func() error {
							return c.Service.RefreshDailyRelayUserStats(apicontext.New())
						})
					case <-ctx.Done():
						timer.Stop()
						return
					}
				}
			}()

			return nil
		},
		OnStop: func(context.Context) error {
			if cancel != nil {
				cancel()
			}
			return nil
		},
	})
}

func nextDailyRun(timezone string) time.Time {
	loc := time.Local
	if timezone != "" {
		if loaded, err := time.LoadLocation(timezone); err == nil {
			loc = loaded
		}
	}

	now := time.Now().In(loc)
	// Run at 00:05 to ensure it runs after the hourly cron (which runs at XX:01)
	run := time.Date(now.Year(), now.Month(), now.Day(), 0, 5, 0, 0, loc)
	if !run.After(now) {
		run = run.Add(24 * time.Hour)
	}
	return run
}
