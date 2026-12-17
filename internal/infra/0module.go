package infra

import (
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/channel"
	"go.uber.org/fx"
)

func Module() fx.Option {
	return fx.Module("infra", fx.Provide(
		NewRedis,
		NewMossDBClient,
		NewMossGroupDBClient,
		NewMosaviUserDBClient, // user profile backfill (schema: mosavi_user)
		channel.NewClient,     // thin proxy calling the channel service internal API
	))
}
