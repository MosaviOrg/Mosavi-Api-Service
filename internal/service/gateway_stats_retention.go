package service

import (
	"context"
	"fmt"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
)

const (
	gatewayStatsPurgeBatchSize  = 5000
	gatewayStatsPurgeMaxBatches = 400 // at most 2,000,000 rows per run; the rest is deleted on the next run
	gatewayStatsPurgePause      = 200 * time.Millisecond
)

// GatewayStatsRecordDateZone is the time zone of record_date: the gateway writes the UTC+9 date ("YYYY-MM-DD UTC+9").
// A fixed offset, so the runtime image does not need tzdata.
var GatewayStatsRecordDateZone = time.FixedZone("UTC+9", 9*60*60)

type gatewayStatsPurger interface {
	PurgeBefore(ctx context.Context, opt repo.GatewayStatsPurgeOptions) (repo.GatewayStatsPurgeResult, error)
}

// GatewayStatsRetentionService deletes the rows of the gateway statistics table user_daily_identity_first_stats that
// are older than the configured retention ([GatewayStats] RetentionDays).
type GatewayStatsRetentionService struct {
	repo gatewayStatsPurger
	days int // 0 = off
}

// NewGatewayStatsRetentionService fails start-up when [GatewayStats] RetentionDays is negative.
func NewGatewayStatsRetentionService(r *repo.GatewayStatsRetentionRepo, cfg config.Env) (*GatewayStatsRetentionService, error) {
	days, err := cfg.GatewayStats.GetRetentionDays()
	if err != nil {
		return nil, err
	}
	return &GatewayStatsRetentionService{repo: r, days: days}, nil
}

// RetentionDays is the number of days kept; 0 means the purge is off.
func (s *GatewayStatsRetentionService) RetentionDays() int {
	return s.days
}

// GatewayStatsRetentionCutoff returns the cutoff date (YYYY-MM-DD in UTC+9): rows whose record_date is earlier are
// deleted, so today and the days-1 days before it are kept.
func GatewayStatsRetentionCutoff(now time.Time, days int) string {
	d := now.In(GatewayStatsRecordDateZone)
	day := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, GatewayStatsRecordDateZone)
	return day.AddDate(0, 0, -days).Format(time.DateOnly)
}

// Purge runs one deletion and logs its summary (counts only, never row contents). A failure is returned, with the
// cutoff and what was deleted before it, for the caller to log once.
func (s *GatewayStatsRetentionService) Purge(ctx *apicontext.ApiContext, now time.Time) (repo.GatewayStatsPurgeResult, error) {
	if s.days <= 0 {
		return repo.GatewayStatsPurgeResult{}, nil
	}
	cutoff := GatewayStatsRetentionCutoff(now, s.days)
	res, err := s.repo.PurgeBefore(ctx, repo.GatewayStatsPurgeOptions{
		Cutoff:     cutoff,
		BatchSize:  gatewayStatsPurgeBatchSize,
		MaxBatches: gatewayStatsPurgeMaxBatches,
		Pause:      gatewayStatsPurgePause,
	})
	if err != nil {
		return res, fmt.Errorf("purge of rows before %s stopped after %d deleted rows in %d batches: %w",
			cutoff, res.Deleted, res.Batches, err)
	}
	if !res.Locked {
		log.Infof("[GatewayStatsRetention] skipped: another instance is purging (cutoff=%s)", cutoff)
		return res, nil
	}
	log.Infof("[GatewayStatsRetention] purged: cutoff=%s deleted=%d batches=%d more_left=%t",
		cutoff, res.Deleted, res.Batches, res.Truncated)
	return res, nil
}
