package service

import (
	"fmt"

	resmodel "github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
)

// UserProfileInternalService implements the internal bulk query of user profiles by public key.
// Internal service-to-service call, a pure DB query (v1 does not enable the read-through cache).
type UserProfileInternalService struct {
	repo *repo.UserProfileRepo
}

func NewUserProfileInternalService(r *repo.UserProfileRepo) *UserProfileInternalService {
	return &UserProfileInternalService{repo: r}
}

// GetProfilesByPubkeys queries user profiles in bulk by public key.
// Pubkeys that are not found are omitted from the result; when none are found it returns an empty array (non-nil) and is still a success.
func (s *UserProfileInternalService) GetProfilesByPubkeys(ctx *apicontext.ApiContext, pubkeys []string) ([]*resmodel.GetUserProfileResponse, error) {

	rows, err := s.repo.GetByPubkeys(ctx, pubkeys)
	if err != nil {
		return nil, xerror.WithCause(xerror.UserProfileQueryFailure, fmt.Errorf("[USER_PROFILE_INTERNAL][QUERY_FAILURE] count=%d: %w", len(pubkeys), err))
	}

	profiles := make([]*resmodel.GetUserProfileResponse, 0, len(rows))
	for _, row := range rows {
		profiles = append(profiles, backfillRowToDTO(row))
	}
	return profiles, nil
}
