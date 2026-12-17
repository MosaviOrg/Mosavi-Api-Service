package repo

import (
	"context"
	"errors"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent/apkverify"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
)

// errDBNotInitialized is returned when ApkVerifyRepo is called with nil db
// (e.g. test setups without PostgreSQL). Matches the defensive pattern in
// DailyUserMetricRepo. Production wiring via fx guarantees non-nil db.
var errDBNotInitialized = errors.New("apk verify repo: database client is not initialized")

// ApkVerifyRepo handles read access to APK verify records.
// The signing service writes to the DB directly, and this service is read-only (on a Redis read-through cache miss it queries the DB).
type ApkVerifyRepo struct {
	db *infra.MossDBClient
}

func NewApkVerifyRepo(db *infra.MossDBClient) *ApkVerifyRepo {
	return &ApkVerifyRepo{db: db}
}

// Query looks up an apk_verify row by (package_name, cert_sha256).
// certLower must be lower-hex (caller normalizes).
// Returns *ent.NotFoundError when no row exists.
func (r *ApkVerifyRepo) Query(ctx context.Context, packageName, certLower string) (*ent.ApkVerify, error) {
	if r == nil || r.db == nil || r.db.Client == nil {
		return nil, errDBNotInitialized
	}
	return r.db.Client.ApkVerify.
		Query().
		Where(
			apkverify.PackageNameEQ(packageName),
			apkverify.CertSha256EQ(certLower),
		).
		Only(ctx)
}

// ExistsByScheme checks whether the given scheme is registered in the allow-list.
// Semantics: EXISTS(SELECT 1 FROM apk_verify WHERE scheme = ?), independent of the package name,
// consumed by the QR code scheme check (POST /api/v1/qrcode/preview). Rows with an empty scheme (existing rows not backfilled) naturally do not hit.
func (r *ApkVerifyRepo) ExistsByScheme(ctx context.Context, scheme string) (bool, error) {
	if r == nil || r.db == nil || r.db.Client == nil {
		return false, errDBNotInitialized
	}
	return r.db.Client.ApkVerify.
		Query().
		Where(apkverify.SchemeEQ(scheme)).
		Exist(ctx)
}
