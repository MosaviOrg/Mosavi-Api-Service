package service

import (
	"context"
)

// Cron aggregates the service methods callable in cron mode (one-off container tasks / functions).
//
// The design follows service.Cron of Mosavi-Channel-Service: add one method here per job,
// which delegates internally to the concrete business service (UserProfileBackfillService / ...),
// and the runJob switch of cmd/cron dispatches to these methods by job name.
//
// Note: it differs from the internal/cron/ package - that one registers tickers inside the HTTP server process,
// while this struct aggregates the methods for short-lived one-off runs. The names are easy to confuse but the purposes differ.
type Cron struct {
	UserProfileBackfill *UserProfileBackfillService //
}

// NewCron is the fx.Provide entry point.
func NewCron(upb *UserProfileBackfillService) *Cron {
	return &Cron{UserProfileBackfill: upb}
}

// RunUserProfileBackfill triggers the one-off user profile backfill.
func (c *Cron) RunUserProfileBackfill(ctx context.Context, batchSize int, dryRun, reset bool) (*BackfillResult, error) {
	return c.UserProfileBackfill.Run(ctx, batchSize, dryRun, reset)
}
