package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
	"github.com/go-redis/redis"
)

// qrcodeSchemeKeyPrefix is the key prefix of the scheme allow-list read-through cache, shaped like QR_SCHEME:{scheme_lower}.
const qrcodeSchemeKeyPrefix = "QR_SCHEME:"

// qrcodeSchemeCacheTTL is the expiry of positive-hit cache entries. The allow-list is small and calls are infrequent,
// so only **positive hits** (valid schemes) are cached; a medium TTL covers the extreme case of a scheme being removed.
const qrcodeSchemeCacheTTL = 6 * time.Hour

// schemeExistChecker is the minimal dependency abstraction of QrcodeService for reading the allow-list,
// which *repo.ApkVerifyRepo satisfies naturally (ExistsByScheme). Extracting an interface makes it easy to inject a fake in unit tests.
type schemeExistChecker interface {
	ExistsByScheme(ctx context.Context, scheme string) (bool, error)
}

// QrcodeService provides the QR code scheme validity check.
//
// The basis of the check = the scheme allow-list registered in the apk_verify table;
// it only decides whether the scheme is valid, does not parse the QR business type and returns no business metadata.
//
// Read-through cache (same approach as ApkVerifyService):
//   - Redis first, a positive hit -> valid
//   - miss / Redis error -> query the DB (source of truth) -> on a hit backfill the positive cache
//   - **negative results are not cached**: avoids a stale negative cache blocking schemes the signing service adds later
//
// qrcodeCacheFailures bounds the WARN lines of Redis failures (one per minute, the rest at DEBUG): during a Redis outage
// every request falls back to the DB.
var qrcodeCacheFailures = log.NewLimiter(time.Minute)

type QrcodeService struct {
	redisClient *infra.Redis
	checker     schemeExistChecker
}

func NewQrcodeService(r *infra.Redis, apkRepo *repo.ApkVerifyRepo) *QrcodeService {
	return &QrcodeService{redisClient: r, checker: apkRepo}
}

// ValidateScheme checks whether the given scheme is a valid Mosavi App own-protocol scheme.
//
// A scheme is case-insensitive according to RFC3986, so it is normalized to lowercase before querying.
//
// Returns:
//   - nil                          : allow-list hit (valid)
//   - QRCodeSchemeUnsupported(6506): miss / not supported yet
//   - ApkQueryFailure(6502)        : allow-list DB query failed
func (s *QrcodeService) ValidateScheme(ctx context.Context, scheme string) error {
	normalized := strings.ToLower(scheme)

	// ===== Cache first: Redis positive hit =====
	if s.cacheHit(normalized) {
		log.Debugf("[Qrcode] source=cache scheme=%q", normalized)
		return nil
	}

	// ===== Source of truth: DB =====
	exists, err := s.checker.ExistsByScheme(ctx, normalized)
	if err != nil {
		// logged once by the controller, with the trace ids
		return xerror.WithCause(xerror.ApkQueryFailure, fmt.Errorf("[Qrcode] scheme allow-list query: %w", err))
	}
	if !exists {
		return xerror.QRCodeSchemeUnsupported
	}

	log.Debugf("[Qrcode] source=db scheme=%q", normalized)
	// Backfill only positive hits; on failure only log, without affecting the main flow
	s.cacheSet(normalized)
	return nil
}

// cacheHit checks whether Redis has already cached the scheme as valid (positive hit).
// Redis not configured / miss / error always returns false (degrades to querying the DB, the cache is optional).
func (s *QrcodeService) cacheHit(normalized string) bool {
	if s.redisClient == nil || s.redisClient.Client == nil {
		return false
	}
	key := qrcodeSchemeKeyPrefix + normalized
	err := s.redisClient.Client.Get(key).Err()
	if err == nil {
		return true
	}
	if err != redis.Nil {
		qrcodeCacheFailures.Warnf(nil, "[Qrcode] redis read failed, falling back to the DB, scheme=%q: %s", normalized, log.SafeErr(err))
	}
	return false
}

// cacheSet backfills the positive-hit cache (TTL). When Redis is not configured or fails it only does log_warn, without affecting the main flow.
func (s *QrcodeService) cacheSet(normalized string) {
	if s.redisClient == nil || s.redisClient.Client == nil {
		return
	}
	key := qrcodeSchemeKeyPrefix + normalized
	if err := s.redisClient.Client.Set(key, "1", qrcodeSchemeCacheTTL).Err(); err != nil {
		qrcodeCacheFailures.Warnf(nil, "[Qrcode] cache set failed, scheme=%q: %s", normalized, log.SafeErr(err))
	}
}
