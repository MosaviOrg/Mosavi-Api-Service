package repo

import (
	"context"
	"fmt"
	"strings"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent_user/userprofile"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
)

// UserProfileRepo handles the online reads and writes of mosavi_user.user_profile
// and the read-only bulk query by public key.
// It reuses the MosaviUserDBClient introduced by the user profile backfill (ent_user + RawDB).
type UserProfileRepo struct {
	userDB           *infra.MosaviUserDBClient
	userProfileTable string
}

// ExistsByPubkey checks whether the given pubkey already has a user profile record (existence check before creation).
func (r *UserProfileRepo) ExistsByPubkey(ctx context.Context, pubkey string) (bool, error) {
	return r.userDB.Client.UserProfile.Query().Where(userprofile.ID(pubkey)).Exist(ctx)
}

func NewUserProfileRepo(userDB *infra.MosaviUserDBClient, cfg config.Env) *UserProfileRepo {
	schema := cfg.MosaviUserDB.Path
	if schema == "" {
		schema = "mosavi_user"
	}
	return &UserProfileRepo{
		userDB:           userDB,
		userProfileTable: fmt.Sprintf("%s.%s", schema, "user_profile"),
	}
}

// GetByPubkeys queries user profiles in bulk by public key.
// The primary key is pubkey (the ent ID column maps to pubkey), and userprofile.IDIn is used for WHERE pubkey IN (...).
// Pubkeys that are not found are naturally absent and are not treated as errors. Returned rows are mapped to ProfileRow (same definition as the backfill).
func (r *UserProfileRepo) GetByPubkeys(ctx context.Context, pubkeys []string) ([]ProfileRow, error) {
	// Defensive: an empty slice returns directly, so a caller without binding cannot hit the DB with IN () .
	if len(pubkeys) == 0 {
		return []ProfileRow{}, nil
	}

	entities, err := r.userDB.Client.UserProfile.Query().
		Where(userprofile.IDIn(pubkeys...)).
		All(ctx)
	if err != nil {
		return nil, err
	}

	rows := make([]ProfileRow, 0, len(entities))
	for _, e := range entities {
		rows = append(rows, ProfileRow{
			Pubkey:    e.ID,
			Name:      e.Name,
			Avatar:    e.Avatar,
			About:     e.About,
			Nip05:     e.Nip05,
			Lud16:     e.Lud16,
			Gender:    e.Gender,
			Location:  e.Location,
			Deleted:   e.Deleted,
			CreatedAt: e.CreatedAt,
		})
	}
	return rows, nil
}

// ProfileUpsert is the input of updating a user profile (PUT /api/v1/me/profile).
// Optional fields are pointers: nil means the field did not appear in content (skipped on upsert, keeping the original value).
type ProfileUpsert struct {
	Pubkey     string
	Name       string // required, always in the column set
	NameRomaji string // precomputed from name, always in the column set (kept in sync with name)
	NameGroup  string // precomputed from name, always in the column set (kept in sync with name)
	Avatar     *string
	About      *string
	Nip05      *string
	Lud16      *string
	Gender     *string
	Location   *string
	Deleted    *bool
	CreatedAt  int64
	RawContent string
	ParseOK    bool
	InsertedAt int64
}

// UpsertProfile dynamic column-set upsert: writes only the fields that appear in content; optional fields that do not appear stay out of
// INSERT/SET (keeping the original value). created_at guard: update only when the new event's created_at >= the existing one, so an old event cannot overwrite.
func (r *UserProfileRepo) UpsertProfile(ctx context.Context, u ProfileUpsert) error {
	if r.userDB == nil || r.userDB.RawDB == nil {
		return fmt.Errorf("mosavi_user db client is not initialized")
	}
	query, args := buildUpsertProfileQuery(r.userProfileTable, u)
	if _, err := r.userDB.RawDB.ExecContext(ctx, query, args...); err != nil {
		log.Debugf("[UserProfileRepo] upsert profile failed: %v", err)
		return err
	}
	return nil
}

// buildUpsertProfileQuery builds the dynamic column-set upsert SQL and its arguments (a pure function, easy to unit test).
// Required columns are always written; an optional field enters the column set and SET only when its pointer is non-nil (it appeared in content);
// pubkey is not in SET; with the created_at guard. Column names are a hard-coded allow-list and values are parameterized via $N.
func buildUpsertProfileQuery(table string, u ProfileUpsert) (string, []any) {
	// Required columns (name_romaji/name_group are precomputed from name and always written together with name)
	cols := []string{"pubkey", "name", "name_romaji", "name_group"}
	args := []any{u.Pubkey, u.Name, u.NameRomaji, u.NameGroup}

	// Dynamic optional columns: written only when they appear in content (pointer non-nil)
	if u.Avatar != nil {
		cols, args = append(cols, "avatar"), append(args, *u.Avatar)
	}
	if u.About != nil {
		cols, args = append(cols, "about"), append(args, *u.About)
	}
	if u.Nip05 != nil {
		cols, args = append(cols, "nip05"), append(args, *u.Nip05)
	}
	if u.Lud16 != nil {
		cols, args = append(cols, "lud16"), append(args, *u.Lud16)
	}
	if u.Gender != nil {
		cols, args = append(cols, "gender"), append(args, *u.Gender)
	}
	if u.Location != nil {
		cols, args = append(cols, "location"), append(args, *u.Location)
	}
	if u.Deleted != nil {
		cols, args = append(cols, "deleted"), append(args, *u.Deleted)
	}

	// Trailing required columns (metadata)
	cols = append(cols, "created_at", "raw_content", "parse_ok", "inserted_at")
	args = append(args, u.CreatedAt, u.RawContent, u.ParseOK, u.InsertedAt)

	placeholders := make([]string, len(cols))
	setParts := make([]string, 0, len(cols)-1)
	for i, c := range cols {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		if c == "pubkey" {
			continue // the conflict key does not enter SET
		}
		setParts = append(setParts, fmt.Sprintf("%s=EXCLUDED.%s", c, c))
	}

	query := fmt.Sprintf(`INSERT INTO %s (%s)
VALUES (%s)
ON CONFLICT (pubkey) DO UPDATE SET %s
WHERE EXCLUDED.created_at >= %s.created_at`,
		table, strings.Join(cols, ","), strings.Join(placeholders, ","),
		strings.Join(setParts, ","), table)

	return query, args
}
