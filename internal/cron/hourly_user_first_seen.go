package cron

import (
	"context"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/service"
	"go.uber.org/fx"
)

type HourlyUserFirstSeenCron struct {
	fx.In

	Lifecycle fx.Lifecycle
	Service   *service.RelayUserStatsService
	Config    config.Env
}

func RegisterHourlyUserFirstSeenCron(c HourlyUserFirstSeenCron) {
	var cancel context.CancelFunc

	c.Lifecycle.Append(fx.Hook{
		OnStart: func(context.Context) error {
			ctx, cancelFunc := context.WithCancel(context.Background())
			cancel = cancelFunc

			go func() {
				// Run immediately on startup
				runTick("[HourlyUserFirstSeenCron]", "startup refresh", func() error {
					return c.Service.RefreshHourlyUserFirstSeen(apicontext.New(), true)
				})

				for {
					next := nextHourlyRun(c.Config.Sql.Timezone)
					timer := time.NewTimer(time.Until(next))
					select {
					case <-timer.C:
						runTick("[HourlyUserFirstSeenCron]", "scheduled refresh", func() error {
							return c.Service.RefreshHourlyUserFirstSeen(apicontext.New(), false)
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

func nextHourlyRun(timezone string) time.Time {
	loc := time.Local
	if timezone != "" {
		if loaded, err := time.LoadLocation(timezone); err == nil {
			loc = loaded
		}
	}

	now := time.Now().In(loc)
	// Schedule for the start of the next hour plus 1 minute to ensure the hour has started
	run := time.Date(now.Year(), now.Month(), now.Day(), now.Hour()+1, 1, 0, 0, loc)
	if !run.After(now) {
		run = run.Add(1 * time.Hour)
	}
	return run
}
