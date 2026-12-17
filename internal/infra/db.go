package infra

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	entsql "entgo.io/ent/dialect/sql"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	_ "github.com/lib/pq"
)

type MossDBClient struct {
	Client *ent.Client
	RawDB  *sql.DB
}

type Config struct {
	Addr string `toml:"addr"`
	User string `toml:"user"`
	Pass string `toml:"pass"`
	Name string `toml:"name"`
}

// NewMossDBClient creates and returns a MossDBClient instance
func NewMossDBClient(config config.Env) *MossDBClient {
	client, rawDB := NewClient(config, config.Sql.Path)
	return &MossDBClient{
		Client: client,
		RawDB:  rawDB,
	}
}

func NewClient(config config.Env, schema string) (*ent.Client, *sql.DB) {
	envSql := config.Sql

	// The connection string contains the database password and must not be logged.
	dsn := postgresDSN(envSql.Host, envSql.Port, envSql.User, envSql.Password, envSql.Name, envSql.SSLMode, envSql.Timezone, schema, false)
	var err error
	drv, err := entsql.Open("postgres", dsn)
	if err != nil {
		log.Fatalf("failed opening connection to postgres: %s", log.SafeErr(err))
	}
	db := drv.DB()
	db.SetMaxOpenConns(100)
	db.SetMaxIdleConns(50)
	db.SetConnMaxLifetime(5 * time.Minute)
	db.SetConnMaxIdleTime(30 * time.Minute)
	client := ent.NewClient(ent.Driver(drv))
	// Migrate / initialize the database schema
	if err := client.Schema.Create(context.Background()); err != nil {
		log.Fatalf("failed creating schema resources: %s", log.SafeErr(err))
	}
	log.Infof("main database connected and schema migrated, schema=%s", schema)
	return client, db
}

// CheckDatabaseConnection tests whether the database connection is alive
func CheckDatabaseConnection(mossDB *MossDBClient) error {
	// Run a simple query to detect the database connection
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := mossDB.Client.Feedback.Query().Limit(1).All(ctx)
	if err != nil {
		return fmt.Errorf("database connection check: %w", err)
	}
	return nil
}
