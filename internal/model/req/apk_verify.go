package req

// VerifyApkParams - request body of POST /api/v1/lease/lookup and /api/v1/internal/lease/lookup
//
// package_name: Android application package name. Use the value the client gets from Context.getPackageName().
//               The signing service writes two records per APK: the re-signed package uses a randomized package name, the original package uses the original package name,
//               so both installation sources hit. Identity is guaranteed by cert_sha256.
// cert_sha256:  SHA256 of the X.509 signing certificate (the fingerprint reported by apksigner --print-certs / Android signingInfo),
//               hex-encoded, 64 characters, case-insensitive. **Required**.
// hash:         optional. SHA256 of the signed APK file, hex-encoded, 64 characters, case-insensitive.
//               If sent, it is compared with apk_sha256 in the record; if not sent, only a hit on (pkg, cert_sha256) is verified.
//
// A match on the required fields is a "hit"; any mismatch / hash sent but not matching -> uniformly return 6505 (anti-probing)
type VerifyApkParams struct {
	PackageName string `json:"package_name" binding:"required"`
	CertSha256  string `json:"cert_sha256"  binding:"required,hexadecimal,len=64"`
	Hash        string `json:"hash"         binding:"omitempty,hexadecimal,len=64"`
}
