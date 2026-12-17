package service

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
	"github.com/go-redis/redis"
)

// The Redis key looks like: APK_VERIFY:{package_name}:{cert_sha256_lower_hex}
// The signing service writes to the DB directly and does not write Redis; this key is
// backfilled on demand by this service as a **read-through cache** (TTL 180 days), and the DB is the source of truth.
// The signing service writes two records per APK, so package_name has two forms:
//   - randomized package name (re-signed package, = the client's getPackageName()) + the currently rotated certificate;
//   - original package name (original package that was not re-signed) + the certificate that comes with the original APK (written only when a new version is released).
//
// Whichever the client has installed, querying directly with the runtime getPackageName() + signingInfo hits.
const apkVerifyKeyPrefix = "APK_VERIFY:"

// apkVerifyCacheTTL is the expiry of the backfilled Redis cache (read-through cache, the DB is the source of truth).
const apkVerifyCacheTTL = 180 * 24 * time.Hour

// ApkRecord is the JSON structure in the Redis cache and is also reused as the value type passed around inside the service
// (DB hit -> entToRecord -> backfill Redis / hash comparison).
// Note: it is no longer the response of the /lease/lookup endpoint; on a hit only VerifyResponse.PackageName is returned externally,
// without exposing the metadata held by the server (apk_filename / signed_at / cert_filename, etc.).
//
// Note: the JSON field name `size` differs from the DB column name `apk_size` (the DB column avoids the ambiguity with the ent field size()
// method); entToRecord maps row.ApkSize -> ApkRecord.Size.
type ApkRecord struct {
	PackageName   string `json:"package_name"`
	ApkSha256     string `json:"apk_sha256"`
	ApkFilename   string `json:"apk_filename"`
	SignedAt      string `json:"signed_at"`
	SignedAtEpoch int64  `json:"signed_at_epoch"`
	CertFilename  string `json:"cert_filename"`
	CertSha256    string `json:"cert_sha256"`
	Size          int64  `json:"size"`
}

// VerifyResponse is the response data structure when /lease/lookup hits.
// It returns only package_name as the "verification passed" receipt and does not expose the other metadata held by the server
// (apk_sha256 / apk_filename / signed_at / cert_filename / size, etc.);
// the client only cares about pass or fail, and an attacker who decompiles the app cannot get extra fingerprints either.
type VerifyResponse struct {
	PackageName string `json:"package_name"`
}

// ApkVerifyService is the /lease/lookup endpoint handler service.
//
// v2 (read-through cache approach):
//   - cache first: query Redis (APK_VERIFY:{pkg}:{cert})
//   - miss / stale (hash mismatch) / Redis error: query the DB (apk_verify table, written directly by the signing service, source of truth)
//   - after a DB hit, backfill Redis (TTL 180 days) so the next time hits the cache directly
//
// The DB is the source of truth (written directly by the signing service); Redis is only an on-demand backfilled read-through cache,
// and expiry / eviction / unavailability do not affect correctness (it degrades to querying the DB every time).
// apkCacheFailures bounds the WARN lines of Redis failures (the service falls back to the DB on every request during a
// Redis outage); apkMisses bounds the forensic WARN lines of misses (probing by counterfeit packages). One WARN per
// minute each, the rest at DEBUG with a count in the next WARN line.
var (
	apkCacheFailures = log.NewLimiter(time.Minute)
	apkMisses        = log.NewLimiter(time.Minute)
)

type ApkVerifyService struct {
	redisClient   *infra.Redis
	apkVerifyRepo *repo.ApkVerifyRepo
}

func NewApkVerifyService(r *infra.Redis, apkRepo *repo.ApkVerifyRepo) *ApkVerifyService {
	return &ApkVerifyService{redisClient: r, apkVerifyRepo: apkRepo}
}

// Verify checks whether the (packageName, certSha256) pair hits a signing record.
// If hash is also sent, it additionally compares record.ApkSha256 (case-insensitive).
//
// Read-through cache: Redis first -> miss/stale/error -> query the DB -> backfill Redis. The DB is the source of truth.
//
// A miss (6505) logs a Warn forensic entry: externally it still uniformly returns 6505 (anti-probing), but internally it
// distinguishes db_miss / hash_mismatch by cause and carries the caller source. Previously this path was completely silent - the gin access log
// always shows HTTP status 200 (the business code is in the body), so probing by counterfeit packages could neither be traced back nor alerted on.
//
// Error codes:
//   - ApkRecordNotFound (6505): the DB also misses after a cache miss / hash mismatch (anti-probing)
//   - ApkQueryFailure   (6502): a real DB error
//   - ApkMetaParseFailure (6503): corrupted cache JSON (not fatal here, it has already degraded to querying the DB)
func (s *ApkVerifyService) Verify(ctx *apicontext.ApiContext, packageName, certSha256, hash string) (*ApkRecord, error) {
	logger := log.WithTraceIds(ctx.GetTraceId(), ctx.GetRootTraceId())
	certLower := strings.ToLower(certSha256)

	// ===== Cache first: Redis =====
	if rec, rerr := s.readFromRedis(packageName, certLower); rerr == nil {
		// Cache hit + hash consistent (or not sent) -> return directly
		if hash == "" || strings.EqualFold(rec.ApkSha256, hash) {
			logger.Debugf("[ApkVerify] source=cache pkg=%q", packageName)
			return rec, nil
		}
		// Hit but hash mismatch -> the cache may be stale, fall through to the DB to re-check (the DB always decides)
	} else if rerr != xerror.ApkRecordNotFound {
		// Redis infrastructure error / corrupted JSON -> not fatal, degrade to querying the DB (the cache is optional)
		apkCacheFailures.Warnf(logger, "[ApkVerify] redis read failed, falling back to the DB, pkg=%q: %s", packageName, describeCacheErr(rerr))
	}
	// Cache miss / stale / Redis error -> query the DB

	// ===== Source of truth: DB =====
	row, err := s.apkVerifyRepo.Query(ctx, packageName, certLower)
	if err != nil {
		if ent.IsNotFound(err) {
			// pkg uses %q: package_name has only binding:"required" and no character constraint, and the production log is actually
			// console text format, so printing it as is allows newline injection to forge log lines (cert/hash have hexadecimal validation)
			apkMisses.Warnf(logger, "[ApkVerify] miss reason=db_miss pkg=%q cert=%s hash=%s path=%s",
				packageName, certLower, hash, ctx.Path)
			return nil, xerror.ApkRecordNotFound
		}
		return nil, xerror.WithCause(xerror.ApkQueryFailure, err)
	}
	rec := entToRecord(row)
	logger.Debugf("[ApkVerify] source=db pkg=%q", packageName)

	// Backfill the Redis cache (180 days); on failure only log, without affecting the main flow
	s.cacheToRedis(logger, packageName, certLower, rec)

	if hash != "" && !strings.EqualFold(rec.ApkSha256, hash) {
		apkMisses.Warnf(logger, "[ApkVerify] miss reason=hash_mismatch pkg=%q cert=%s hash=%s path=%s",
			packageName, certLower, hash, ctx.Path)
		return nil, xerror.ApkRecordNotFound
	}
	return rec, nil
}

// readFromRedis fetches an APK record from Redis by key APK_VERIFY:{pkg}:{certLower}.
// Returns ApkRecordNotFound when key missing, ApkQueryFailure on Redis error,
// ApkMetaParseFailure on bad JSON.
func (s *ApkVerifyService) readFromRedis(packageName, certLower string) (*ApkRecord, error) {
	// Key concatenation convention: packageName goes into the key directly without format validation. An Android package name is a dotted Java
	// identifier (containing no ':'), consistent with the concatenation of the ApkResigner.sh write side (OLD_PACKAGE_NAME).
	// Even if the caller injects ':', the key is fully determined by the inputs (packageName, certLower) - it can only construct
	// a key that does not exist -> miss (6505), and cannot hit another party's record without authorization; on the DB side the primary key is the two independent columns (package_name,
	// cert_sha256), unaffected by concatenation ambiguity.
	key := apkVerifyKeyPrefix + packageName + ":" + certLower
	raw, err := s.redisClient.Client.Get(key).Bytes()
	if err == redis.Nil {
		return nil, xerror.ApkRecordNotFound
	}
	if err != nil {
		return nil, xerror.WithCause(xerror.ApkQueryFailure, err)
	}
	var rec ApkRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		return nil, xerror.WithCause(xerror.ApkMetaParseFailure, err)
	}
	return &rec, nil
}

// cacheToRedis backfills a record that hit in the DB into the Redis read-through cache (TTL 180 days).
// On failure it only does log_warn without affecting the main flow (the DB can still be queried next time).
func (s *ApkVerifyService) cacheToRedis(logger *log.ContextLogger, packageName, certLower string, rec *ApkRecord) {
	key := apkVerifyKeyPrefix + packageName + ":" + certLower
	raw, err := json.Marshal(rec)
	if err != nil {
		logger.Warnf("[ApkVerify] cache marshal failed, pkg=%q: %v", packageName, err)
		return
	}
	if err := s.redisClient.Client.Set(key, raw, apkVerifyCacheTTL).Err(); err != nil {
		apkCacheFailures.Warnf(logger, "[ApkVerify] cache set failed, pkg=%q: %s", packageName, log.SafeErr(err))
	}
}

// describeCacheErr returns the text of a readFromRedis error: the coded error plus its sanitised cause.
func describeCacheErr(err error) string {
	if cause := xerror.CauseOf(err); cause != nil {
		return err.Error() + ", cause: " + log.SafeErr(cause)
	}
	return log.SafeErr(err)
}

// entToRecord maps *ent.ApkVerify (DB row) to *ApkRecord (response struct).
func entToRecord(row *ent.ApkVerify) *ApkRecord {
	return &ApkRecord{
		PackageName:   row.PackageName,
		ApkSha256:     row.ApkSha256,
		ApkFilename:   row.ApkFilename,
		SignedAt:      row.SignedAt,
		SignedAtEpoch: row.SignedAtEpoch,
		CertFilename:  row.CertFilename,
		CertSha256:    row.CertSha256,
		Size:          row.ApkSize,
	}
}
