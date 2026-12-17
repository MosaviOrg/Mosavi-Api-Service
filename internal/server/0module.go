package server

import (
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/server/http"
	"go.uber.org/fx"
)

func Module() fx.Option {
	return fx.Module("server", http.Module())
}
