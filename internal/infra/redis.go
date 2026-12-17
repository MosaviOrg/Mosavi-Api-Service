package infra

import (
	"crypto/tls"
	"encoding/json"
	"fmt"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/go-redis/redis"
	"github.com/nbd-wtf/go-nostr"
)

type Redis struct {
	Client *redis.Client
}

func NewRedis(config config.Env) *Redis {
	envRedis := config.Redis

	// Create the Redis connection options
	options := &redis.Options{
		Addr:     envRedis.Host + ":" + envRedis.Port,
		Password: envRedis.Password,
		DB:       envRedis.DB,
	}

	// If the redis-tls flag is true, add the TLS settings
	if envRedis.TLS {
		options.TLSConfig = &tls.Config{
			MinVersion: tls.VersionTLS12,
		}
	}

	client := redis.NewClient(options)

	return &Redis{Client: client}
}

// CheckRedisConnection checks the Redis connection
func (r *Redis) CheckRedisConnection() error {
	pong, err := r.Client.Ping().Result()
	if err != nil {
		return err
	}
	if pong != "PONG" {
		return fmt.Errorf("unexpected response from Redis: %s", pong)
	}
	return nil
}

func (r *Redis) AddPendingNostrEvent(ctx *apicontext.ApiContext, event nostr.Event, typ string) error {
	ctx.Trace()
	const hashKey = "pending_nostr_events"
	compositeKey := fmt.Sprintf("%s:%s", typ, event.ID)

	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal event: %w", err)
	}

	if err := r.Client.HSet(hashKey, compositeKey, data).Err(); err != nil {
		return fmt.Errorf("failed to HSET pending event: %w", err)
	}
	return nil
}
