package repo

import (
	"context"
	"fmt"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	entuser "github.com/MosaviOrg/Mosavi-Api-Service/internal/ent_user"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent_user/userpreferences"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
)

// UserPreferenceRepo reads and writes mosavi_user.user_preferences.
// It reuses the MosaviUserDBClient introduced by the user profile backfill (ent_user + RawDB).
type UserPreferenceRepo struct {
	userDB *infra.MosaviUserDBClient
	table  string
}

func NewUserPreferenceRepo(userDB *infra.MosaviUserDBClient, cfg config.Env) *UserPreferenceRepo {
	schema := cfg.MosaviUserDB.Path
	if schema == "" {
		schema = "mosavi_user"
	}
	return &UserPreferenceRepo{
		userDB: userDB,
		table:  fmt.Sprintf("%s.%s", schema, "user_preferences"),
	}
}

// GetRequireApproval reads the caller's preference; with no row it returns the default false (GET has no side effects and does not create a row).
func (r *UserPreferenceRepo) GetRequireApproval(ctx context.Context, pubkey string) (bool, error) {
	row, err := r.userDB.Client.UserPreferences.Query().
		Where(userpreferences.ID(pubkey)).
		Only(ctx)
	if entuser.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return row.RequireApproval, nil
}

// Upsert writes the preference (ON CONFLICT(pubkey)): require_approval / updated_at are updated;
// created_at is written only the first time (it is not in SET on conflict, so the original value is kept). No audit is written.
func (r *UserPreferenceRepo) Upsert(ctx context.Context, pubkey string, requireApproval bool) error {
	if r.userDB == nil || r.userDB.RawDB == nil {
		return fmt.Errorf("mosavi_user db client is not initialized")
	}
	query := fmt.Sprintf(`INSERT INTO %s (pubkey, require_approval, created_at, updated_at)
VALUES ($1, $2, now(), now())
ON CONFLICT (pubkey) DO UPDATE SET require_approval = EXCLUDED.require_approval, updated_at = now()`, r.table)
	if _, err := r.userDB.RawDB.ExecContext(ctx, query, pubkey, requireApproval); err != nil {
		log.Debugf("[UserPreferenceRepo] upsert failed: %v", err)
		return err
	}
	return nil
}
