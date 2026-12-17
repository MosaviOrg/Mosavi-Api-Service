package infra

import (
	"context"
	"database/sql"
	"time"

	entsql "entgo.io/ent/dialect/sql"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	entuser "github.com/MosaviOrg/Mosavi-Api-Service/internal/ent_user"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	_ "github.com/lib/pq"
)

// MosaviUserDBClient connects to the mosavi_user schema (same database as Sql, different schema),
// and only hosts the two tables user_profile / profile_migration_state.
// Schema.Create of the standalone ent package ent_user only creates this package's 2 tables and does not pollute the main database moss_api.
type MosaviUserDBClient struct {
	Client *entuser.Client
	RawDB  *sql.DB
}

// NewMosaviUserDBClient builds the ent client for mosavi_user.
// Note: it does not reuse NewClient of db.go (which returns the main package types and migrates all tables of the main package).
// Prerequisite: operations has pre-created the empty schema mosavi_user; ent creates tables under this schema automatically, idempotent and restartable.
func NewMosaviUserDBClient(config config.Env) *MosaviUserDBClient {
	env := config.MosaviUserDB
	dsn := postgresDSN(env.Host, env.Port, env.User, env.Password, env.Name, env.SSLMode, env.Timezone, env.Path, false)

	drv, err := entsql.Open("postgres", dsn)
	if err != nil {
		log.Fatalf("failed opening connection to mosavi_user db: %s", log.SafeErr(err))
	}
	db := drv.DB()
	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(5 * time.Minute)
	db.SetConnMaxIdleTime(30 * time.Minute)

	client := entuser.NewClient(entuser.Driver(drv))
	if err := client.Schema.Create(context.Background()); err != nil {
		log.Fatalf("failed creating mosavi_user schema resources: %s", log.SafeErr(err))
	}
	log.Infof("mosavi_user database connected and schema migrated, schema=%s", env.Path)

	return &MosaviUserDBClient{Client: client, RawDB: db}
}
