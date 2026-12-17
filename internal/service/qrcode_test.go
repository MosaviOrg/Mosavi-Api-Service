package service

import (
	"context"
	"errors"
	"testing"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/stretchr/testify/assert"
)

// fakeSchemeChecker records the scheme passed in and returns a preset result, for service unit tests without a DB.
type fakeSchemeChecker struct {
	exists    bool
	err       error
	gotScheme string
	callCount int
}

func (f *fakeSchemeChecker) ExistsByScheme(_ context.Context, scheme string) (bool, error) {
	f.gotScheme = scheme
	f.callCount++
	return f.exists, f.err
}

// newQrcodeSvc builds a service with a nil Redis (cache skipped, goes straight to the DB) + a fake checker.
func newQrcodeSvc(f *fakeSchemeChecker) *QrcodeService {
	return &QrcodeService{redisClient: nil, checker: f}
}

// allow-list hit -> nil (valid).
func TestValidateScheme_Hit(t *testing.T) {
	f := &fakeSchemeChecker{exists: true}
	err := newQrcodeSvc(f).ValidateScheme(context.Background(), "potato")
	assert.NoError(t, err)
}

// miss -> 6506 QRCodeSchemeUnsupported.
func TestValidateScheme_Miss(t *testing.T) {
	f := &fakeSchemeChecker{exists: false}
	err := newQrcodeSvc(f).ValidateScheme(context.Background(), "unknownscheme")
	assert.Equal(t, xerror.QRCodeSchemeUnsupported, err)
}

// DB query failure -> 6502 ApkQueryFailure.
func TestValidateScheme_DBError(t *testing.T) {
	f := &fakeSchemeChecker{err: errors.New("db down")}
	err := newQrcodeSvc(f).ValidateScheme(context.Background(), "potato")
	assert.ErrorIs(t, err, xerror.ApkQueryFailure)
}

// normalize to lowercase before querying, and the DB receives the lowercase scheme.
func TestValidateScheme_NormalizeLowercase(t *testing.T) {
	f := &fakeSchemeChecker{exists: true}
	err := newQrcodeSvc(f).ValidateScheme(context.Background(), "PoTaTo")
	assert.NoError(t, err)
	assert.Equal(t, "potato", f.gotScheme)
}
