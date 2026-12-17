package cron

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestNextGatewayStatsRetentionRun(t *testing.T) {
	utc9 := time.FixedZone("UTC+9", 9*60*60)
	cases := []struct {
		now  time.Time
		want time.Time
	}{
		{time.Date(2026, 12, 17, 1, 0, 0, 0, utc9), time.Date(2026, 12, 17, 4, 30, 0, 0, utc9)},
		{time.Date(2026, 12, 17, 4, 30, 0, 0, utc9), time.Date(2026, 12, 18, 4, 30, 0, 0, utc9)},
		{time.Date(2026, 12, 17, 18, 0, 0, 0, utc9), time.Date(2026, 12, 18, 4, 30, 0, 0, utc9)},
		{time.Date(2026, 12, 31, 18, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 4, 30, 0, 0, utc9)}, // UTC input is evaluated in UTC+9 (01-01 03:00 there)
	}
	for _, c := range cases {
		assert.True(t, c.want.Equal(nextGatewayStatsRetentionRun(c.now)), "now=%s got=%s", c.now, nextGatewayStatsRetentionRun(c.now))
	}
}
