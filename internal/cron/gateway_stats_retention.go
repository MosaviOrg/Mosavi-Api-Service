package cron

import (
	"context"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/service"
	"go.uber.org/fx"
)

// gatewayStatsRetentionStartupDelay is the wait before the first run after start-up (keeps it away from the other
// start-up work).
const gatewayStatsRetentionStartupDelay = 2 * time.Minute

type GatewayStatsRetentionCron struct {
	fx.In

	Lifecycle fx.Lifecycle
	Service   *service.GatewayStatsRetentionService
}

// RegisterGatewayStatsRetentionCron deletes the rows of the gateway statistics table that are older than
// [GatewayStats] RetentionDays, once shortly after start-up and then every day at 04:30 UTC+9 (the time zone of
// record_date). When several instances run, the advisory lock in the repository lets only one of them delete.
// RetentionDays = 0 turns it off.
func RegisterGatewayStatsRetentionCron(c GatewayStatsRetentionCron) {
	days := c.Service.RetentionDays()
	if days <= 0 {
		log.Infof("[GatewayStatsRetentionCron] off ([GatewayStats] RetentionDays = 0): gateway statistics rows are kept")
		return
	}

	var cancel context.CancelFunc
	c.Lifecycle.Append(fx.Hook{
		OnStart: func(context.Context) error {
			ctx, cancelFunc := context.WithCancel(context.Background())
			cancel = cancelFunc
			log.Infof("[GatewayStatsRetentionCron] scheduled: keeps %d days, daily at 04:30 UTC+9, first run in %s",
				days, gatewayStatsRetentionStartupDelay)

			go func() {
				// runTick logs the start, a failure once at ERROR (sanitised) and recovers a panic; Purge logs the
				// summary. The job runs once a day, so a failing database gives one ERROR line per day.
				run := func(what string) {
					runTick("[GatewayStatsRetentionCron]", what, func() error {
						_, err := c.Service.Purge(apicontext.New(), time.Now())
						return err
					})
				}

				timer := time.NewTimer(gatewayStatsRetentionStartupDelay)
				select {
				case <-timer.C:
					run("start-up purge")
				case <-ctx.Done():
					timer.Stop()
					return
				}

				for {
					next := nextGatewayStatsRetentionRun(time.Now())
					timer := time.NewTimer(time.Until(next))
					select {
					case <-timer.C:
						run("scheduled purge")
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

// nextGatewayStatsRetentionRun returns the next 04:30 UTC+9 after now.
func nextGatewayStatsRetentionRun(now time.Time) time.Time {
	zone := service.GatewayStatsRecordDateZone
	n := now.In(zone)
	run := time.Date(n.Year(), n.Month(), n.Day(), 4, 30, 0, 0, zone)
	if !run.After(n) {
		run = run.AddDate(0, 0, 1)
	}
	return run
}
