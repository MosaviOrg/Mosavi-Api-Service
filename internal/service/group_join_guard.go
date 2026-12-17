package service

// Rate limit of the legacy group QR-code join (GET /api/v1/group/join).
//
// Same rule as the join rate limit of Mosavi-Group-Service: the number of distinct groups one pubkey may try to join
// per hour. Retrying the same group does not count again, and several people scanning the code of the same group at
// the same place do not affect each other (the count is per applicant pubkey).
// When Redis is unavailable the request is allowed and a log line is written: this limit is an additional line of
// defence, and a cache failure must not block normal joins.

import (
	"fmt"
	"strconv"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/logmask"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/constant"
)

// distinctSetCounter adds member to the set of key; when the set then exceeds limit and member was new, it takes member back out and returns false
type distinctSetCounter interface {
	AllowDistinct(key, member string, limit int, ttl time.Duration) (bool, error)
}

// redisDistinctCounter is the Redis implementation of distinctSetCounter
type redisDistinctCounter struct {
	rds *infra.Redis
}

func (c redisDistinctCounter) AllowDistinct(key, member string, limit int, ttl time.Duration) (bool, error) {
	pipe := c.rds.Client.TxPipeline()
	added := pipe.SAdd(key, member)
	card := pipe.SCard(key)
	pipe.Expire(key, ttl)
	if _, err := pipe.Exec(); err != nil {
		return true, err
	}
	if added.Val() == 1 && card.Val() > int64(limit) {
		// Rejected even when taking the member back fails (an extra member only makes the count stricter, and it expires with the TTL)
		_ = c.rds.Client.SRem(key, member).Err()
		return false, nil
	}
	return true, nil
}

// JoinRateGuard is the rate limit of the legacy group QR-code join
type JoinRateGuard struct {
	counter distinctSetCounter
	basic   config.Basic
	now     func() time.Time
}

func newJoinRateGuard(env config.Env, rds *infra.Redis) *JoinRateGuard {
	g := &JoinRateGuard{basic: env.Basic, now: time.Now}
	if rds != nil && rds.Client != nil {
		g.counter = redisDistinctCounter{rds: rds}
	}
	return g
}

// joinCounterFailures bounds the WARN lines of rate-counter failures (one per minute, the rest at DEBUG): while Redis
// is unreachable every join is allowed and would otherwise log a line.
var joinCounterFailures = log.NewLimiter(time.Minute)

// Check returns JoinGroupRateLimitError when one pubkey has tried to join more distinct groups within the hour than allowed.
func (g *JoinRateGuard) Check(ctx *apicontext.ApiContext, groupID, pubkey string) error {
	if g == nil || g.counter == nil || g.basic.JoinRateLimitDisabled {
		return nil
	}
	limit := g.basic.GetJoinRatePerPubkeyHourly()
	if limit <= 0 || pubkey == "" {
		return nil
	}
	logger := log.WithTraceIds(ctx.GetTraceId(), ctx.GetRootTraceId())
	bucket := strconv.FormatInt(g.now().Unix()/constant.JoinRateWindowSeconds, 10)
	key := constant.RedisJoinRatePubkeyPrefix + pubkey + ":" + bucket
	ttl := 2 * time.Duration(constant.JoinRateWindowSeconds) * time.Second

	ok, err := g.counter.AllowDistinct(key, groupID, limit, ttl)
	if err != nil {
		joinCounterFailures.Warnf(logger, "join rate counter unavailable, allowing: %s", log.SafeErr(err))
		return nil
	}
	if !ok {
		return xerror.WithCause(xerror.JoinGroupRateLimitError, fmt.Errorf("join rate limit exceeded, pubkey=%s groupID=%s limit=%d", logmask.Pubkey(pubkey), groupID, limit))
	}
	return nil
}
