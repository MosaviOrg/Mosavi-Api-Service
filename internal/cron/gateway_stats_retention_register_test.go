package cron

import (
	"testing"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/service"
	"go.uber.org/fx"
)

// hookCounter is an fx.Lifecycle that only counts the hooks appended to it.
type hookCounter struct{ hooks int }

func (h *hookCounter) Append(fx.Hook) { h.hooks++ }

// RetentionDays = 0 registers nothing; any other value registers the daily job.
func TestRegisterGatewayStatsRetentionCron(t *testing.T) {
	for _, c := range []struct {
		days  int
		hooks int
	}{{0, 0}, {150, 1}} {
		days := c.days
		var cfg config.Env
		cfg.GatewayStats.RetentionDays = &days
		svc, err := service.NewGatewayStatsRetentionService(nil, cfg)
		if err != nil {
			t.Fatal(err)
		}
		lc := &hookCounter{}
		RegisterGatewayStatsRetentionCron(GatewayStatsRetentionCron{Lifecycle: lc, Service: svc})
		if lc.hooks != c.hooks {
			t.Errorf("days=%d: hooks = %d, want %d", c.days, lc.hooks, c.hooks)
		}
	}
}
