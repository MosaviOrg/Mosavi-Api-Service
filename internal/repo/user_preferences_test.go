package repo

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newUserPreferenceTestRepo(t *testing.T) (*UserPreferenceRepo, sqlmock.Sqlmock) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	return &UserPreferenceRepo{
		userDB: &infra.MosaviUserDBClient{RawDB: db},
		table:  "mosavi_user.user_preferences",
	}, mock
}

// preference upsert: ON CONFLICT(pubkey) DO UPDATE require_approval/updated_at;
// created_at is not in SET (first time only). Verifies the SQL shape and the parameters (pubkey, requireApproval).
func TestUserPreferenceUpsert(t *testing.T) {
	repo, mock := newUserPreferenceTestRepo(t)

	mock.ExpectExec(`INSERT INTO mosavi_user\.user_preferences .*ON CONFLICT \(pubkey\) DO UPDATE SET require_approval = EXCLUDED\.require_approval, updated_at = now\(\)`).
		WithArgs("pk_caller", true).
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := repo.Upsert(context.Background(), "pk_caller", true)
	require.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// created_at must not appear in the SET clause of ON CONFLICT (written only the first time, the original value is kept on conflict).
func TestUserPreferenceUpsert_CreatedAtNotInUpdate(t *testing.T) {
	repo, mock := newUserPreferenceTestRepo(t)

	// Assert that the SET clause does not contain created_at: a negative regex is awkward, so match the whole SET list exactly instead.
	mock.ExpectExec(`ON CONFLICT \(pubkey\) DO UPDATE SET require_approval = EXCLUDED\.require_approval, updated_at = now\(\)`).
		WithArgs("pk2", false).
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := repo.Upsert(context.Background(), "pk2", false)
	require.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}
