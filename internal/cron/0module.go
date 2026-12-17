package cron

import (
	"go.uber.org/fx"
)

func Module() fx.Option {
	return fx.Options(
		fx.Invoke(RegisterRelayUserStatsCron),
		fx.Invoke(RegisterHourlyUserFirstSeenCron),
		fx.Invoke(RegisterGatewayStatsRetentionCron),
	)
}
