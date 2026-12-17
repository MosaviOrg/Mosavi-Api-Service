package service

import (
	"fmt"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
)

// PreferenceService implements reading and writing my preferences:
//   - updateMyPreferences (PUT /api/v1/me/preferences)
//   - getMyPreferences (GET /api/v1/me/preferences)
//
// Preference data is stored in mosavi_user.user_preferences; the logic lives entirely in Mosavi-Api-Service and does not depend on the channel service; no audit is written.
type PreferenceService struct {
	repo *repo.UserPreferenceRepo
}

func NewPreferenceService(r *repo.UserPreferenceRepo) *PreferenceService {
	return &PreferenceService{repo: r}
}

// GetMyPreferences reads the preference (GET /api/v1/me/preferences); with no row it returns the default false (GET has no side effects and does not create a row).
func (s *PreferenceService) GetMyPreferences(ctx *apicontext.ApiContext, callerPubkey string) (*res.MyPreferences, error) {
	requireApproval, err := s.repo.GetRequireApproval(ctx, callerPubkey)
	if err != nil {
		return nil, xerror.WithCause(xerror.UserPreferenceQueryFailure, fmt.Errorf("[PREFERENCE][QUERY_FAILURE]: %w", err))
	}
	return &res.MyPreferences{RequireApproval: requireApproval}, nil
}

// UpdateMyPreferences writes the preference (PUT /api/v1/me/preferences): upsert, no audit.
func (s *PreferenceService) UpdateMyPreferences(ctx *apicontext.ApiContext, requireApproval bool, callerPubkey string) error {
	if err := s.repo.Upsert(ctx, callerPubkey, requireApproval); err != nil {
		return xerror.WithCause(xerror.UserPreferenceUpsertFailure, fmt.Errorf("[PREFERENCE][UPSERT_FAILURE]: %w", err))
	}
	return nil
}
