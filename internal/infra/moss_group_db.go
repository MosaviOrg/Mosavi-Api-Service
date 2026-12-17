package infra

import (
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type MossGroupDBClient struct {
	DB *gorm.DB
}

// NewMossGroupDBClient creates and returns a MossGroupDBClient instance
func NewMossGroupDBClient(config config.Env) *MossGroupDBClient {
	env := config.MosaviGroupDB
	// timezone stays unescaped: the GORM postgres driver reads it from the raw DSN text
	dsn := postgresDSN(env.Host, env.Port, env.User, env.Password, env.Name, env.SSLMode, env.Timezone, env.Path, true)

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		// Slow (>200 ms) and failed statements at WARN through the repository logger, with placeholders only:
		// the SQL never shows the bound values (user data).
		Logger: newGormLogger(),
	})
	if err != nil {
		log.Fatalf("failed opening moss group db: %s", log.SafeErr(err))
	}

	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("failed getting moss group db: %s", log.SafeErr(err))
	}
	sqlDB.SetMaxOpenConns(50)
	sqlDB.SetMaxIdleConns(25)
	sqlDB.SetConnMaxLifetime(5 * time.Minute)
	sqlDB.SetConnMaxIdleTime(30 * time.Minute)

	return &MossGroupDBClient{DB: db}
}
