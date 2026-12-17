package service

import (
	"fmt"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
)

type Health struct {
	redisClient  *infra.Redis
	postDataBase *infra.MossDBClient
}

func NewHealth(redis *infra.Redis, db *infra.MossDBClient) *Health {
	return &Health{redisClient: redis, postDataBase: db}
}

func (s *Health) HealthCheck(ctx *apicontext.ApiContext) (string, error) {
	ctx.Trace()
	log.Debug("Performing health check")

	var dbStatus, redisStatus string

	// Check the database connection
	if err := infra.CheckDatabaseConnection(s.postDataBase); err != nil {
		dbStatus = "Database connection failed: " + err.Error()
		return dbStatus, xerror.WithCause(xerror.HealthCheckDbFailure, err) // logged once (sanitised) by the controller
	} else {
		dbStatus = "Database is connected"
	}

	// Check the Redis connection
	if err := s.redisClient.CheckRedisConnection(); err != nil {
		redisStatus = "Redis connection failed: " + err.Error()
		return redisStatus, xerror.WithCause(xerror.HealthCheckRedisFailure, err) // logged once (sanitised) by the controller
	} else {
		redisStatus = "Redis is connected"
	}

	var checkResult = fmt.Sprintf("Database Status: %s, Redis Status: %s", dbStatus, redisStatus)

	return checkResult, nil
}
