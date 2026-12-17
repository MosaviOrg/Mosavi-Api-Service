package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The cutoff follows the UTC+9 date of record_date: it changes at midnight UTC+9.
func TestGatewayStatsRetentionCutoff(t *testing.T) {
	cases := []struct {
		now  time.Time
		days int
		want string
	}{
		{time.Date(2026, 12, 16, 15, 0, 0, 0, time.UTC), 150, "2026-07-20"},  // UTC+9 12-17 00:00
		{time.Date(2026, 12, 16, 14, 59, 0, 0, time.UTC), 150, "2026-07-19"}, // UTC+9 12-16 23:59
		{time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC), 150, "2026-07-20"},   // UTC+9 12-17 18:00
		{time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), 150, "2025-10-02"},     // across a year boundary and February
		{time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC), 30, "2026-11-17"},
		{time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC), 1, "2026-12-16"}, // 1 day: only today is kept
	}
	for _, c := range cases {
		assert.Equal(t, c.want, GatewayStatsRetentionCutoff(c.now, c.days), "%s days=%d", c.now, c.days)
	}
}

type fakePurger struct {
	got   repo.GatewayStatsPurgeOptions
	calls int
	res   repo.GatewayStatsPurgeResult
	err   error
}

func (f *fakePurger) PurgeBefore(_ context.Context, opt repo.GatewayStatsPurgeOptions) (repo.GatewayStatsPurgeResult, error) {
	f.got = opt
	f.calls++
	return f.res, f.err
}

func TestGatewayStatsRetentionPurgePassesOptions(t *testing.T) {
	f := &fakePurger{res: repo.GatewayStatsPurgeResult{Deleted: 3, Batches: 1, Locked: true}}
	s := &GatewayStatsRetentionService{repo: f, days: config.DefaultGatewayStatsRetentionDays}

	res, err := s.Purge(apicontext.New(), time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	assert.Equal(t, int64(3), res.Deleted)
	assert.Equal(t, repo.GatewayStatsPurgeOptions{
		Cutoff:     "2026-07-20",
		BatchSize:  gatewayStatsPurgeBatchSize,
		MaxBatches: gatewayStatsPurgeMaxBatches,
		Pause:      gatewayStatsPurgePause,
	}, f.got)
}

// The returned error says what was done before the failure; the caller logs it once.
func TestGatewayStatsRetentionPurgeError(t *testing.T) {
	f := &fakePurger{res: repo.GatewayStatsPurgeResult{Deleted: 10, Batches: 2, Locked: true}, err: errors.New("x")}
	s := &GatewayStatsRetentionService{repo: f, days: 150}
	_, err := s.Purge(apicontext.New(), time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "before 2026-07-20 stopped after 10 deleted rows in 2 batches")
}

func TestGatewayStatsRetentionPurgeSkipped(t *testing.T) {
	s := &GatewayStatsRetentionService{repo: &fakePurger{res: repo.GatewayStatsPurgeResult{Locked: false}}, days: 150}
	res, err := s.Purge(apicontext.New(), time.Now())
	require.NoError(t, err)
	assert.False(t, res.Locked)
}

// RetentionDays = 0: Purge does not touch the database.
func TestGatewayStatsRetentionOff(t *testing.T) {
	f := &fakePurger{}
	s := &GatewayStatsRetentionService{repo: f, days: 0}
	_, err := s.Purge(apicontext.New(), time.Now())
	require.NoError(t, err)
	assert.Zero(t, f.calls)
}

// The constructor takes the configured value (unset = 150) and refuses a negative one.
func TestNewGatewayStatsRetentionService(t *testing.T) {
	days := func(v int) *int { return &v }
	for _, c := range []struct {
		name    string
		value   *int
		want    int
		wantErr bool
	}{
		{"unset", nil, 150, false},
		{"off", days(0), 0, false},
		{"set", days(30), 30, false},
		{"negative", days(-1), 0, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			var cfg config.Env
			cfg.GatewayStats.RetentionDays = c.value
			s, err := NewGatewayStatsRetentionService(nil, cfg)
			if c.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, c.want, s.RetentionDays())
		})
	}
}
