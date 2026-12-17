// Package cron is the entry point of the cron mode (a sibling of cmd/server).
//
// It is launched by a container scheduler (a scheduled event starting a container task or function),
// and the container exits after running the given job. The fx wiring goes through app.NewCron and includes no HTTP server and none of the
// resident tickers of the internal/cron package (so short-lived jobs do not start a 1h timer).
//
// To add a job: add a case to the runJob switch, hang the implementation on the matching
// internal/service.Cron method; job-name constants are kept in internal/constants/cron_constants.go.
//
// Business parameters come from CLI flags, not env.toml, so one image supports many schedules; the
// container command configured by the scheduler (function image command or task command override)
// decides the args. Flags are parsed by the top-level FlagSet in main.go; only typed parameters are received here.
package cron

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/fx"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/app"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/constants"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/service"
)

// Run starts the fx App in cron mode, runs the given job and exits.
// On failure it exits with a non-zero status via log.Fatalf so that the scheduler can detect it.
//
// Flow:
//  1. fx.New: triggers the runJob wrapped in fx.Invoke (protected by panic-recover)
//  2. a.Start: cron mode currently has no OnStart hook, so it succeeds immediately
//  3. a.Stop:  fx tears down in reverse order (the infra layer closes the DB / Redis clients)
//  4. Finally check jobErr and exit; even if the job fails, resources still go through Stop cleanup
func Run(jobName string, batchSize int, dryRun, reset bool) {
	if jobName == "" {
		log.Fatalf("cron mode: -job is required (e.g. %s)", constants.JobUserProfileBackfill)
	}

	ctx := context.Background()

	var jobErr error
	a := app.NewCron(
		fx.Invoke(func(s *service.Cron) {
			jobErr = protectJob(jobName, func() error {
				return runJob(ctx, jobName, batchSize, dryRun, reset, s)
			})
		}),
	)

	if err := a.Err(); err != nil {
		log.Fatalf("cron app construction failed: %s", log.SafeErr(err))
	}
	if err := a.Start(ctx); err != nil {
		log.Fatalf("cron app start failed: %s", log.SafeErr(err))
	}
	if err := a.Stop(ctx); err != nil {
		// A Stop failure is only logged with Errorf: the job result is the primary signal and a cleanup error must not mask the job status
		log.Errorf("cron app stop returned error: %s", log.SafeErr(err))
	}
	if jobErr != nil {
		log.Fatalf("cron job %s failed: %s", jobName, log.SafeErr(jobErr))
	}
}

// protectJob runs a job and turns a panic into an error; the panic is logged at ERROR with its stack, so the cause is
// not lost when the process then exits through Fatalf.
func protectJob(jobName string, job func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			log.Recovered(nil, "cron job "+jobName, r)
			err = fmt.Errorf("panic in cron job %s: %v", jobName, r)
		}
	}()
	return job()
}

// runJob dispatches by name to a service.Cron method; to add a job, add a case to this switch
// and update the constants in internal/constants/cron_constants.go as well.
func runJob(ctx context.Context, name string, batchSize int, dryRun, reset bool, c *service.Cron) error {
	log.Infof("%s job start: %s", constants.LogPrefixCron, name)
	switch name {
	case constants.JobUserProfileBackfill:
		return runUserProfileBackfill(ctx, batchSize, dryRun, reset, c)
	default:
		return fmt.Errorf("unknown job: %s", name)
	}
}

func runUserProfileBackfill(ctx context.Context, batchSize int, dryRun, reset bool, c *service.Cron) error {
	// A one-off historical backfill may be large, so allow a generous timeout
	runCtx, cancel := context.WithTimeout(ctx, 60*time.Minute)
	defer cancel()

	res, err := c.RunUserProfileBackfill(runCtx, batchSize, dryRun, reset)
	if err != nil {
		return fmt.Errorf("user_profile_backfill run: %w", err)
	}
	log.Infof("%s job %s done scanned=%d upserted=%d badParse=%d dryRun=%v reset=%v duration=%s",
		constants.LogPrefixCron, constants.JobUserProfileBackfill,
		res.Scanned, res.Upserted, res.BadParse, dryRun, reset, res.Duration)
	return nil
}
