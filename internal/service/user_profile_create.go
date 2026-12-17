package service

import (
	"fmt"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
)

// CreateMyProfile creates a user profile:
// shared validation -> existence check (already exists -> 6605) -> upsert -> publish.
// The only difference from UpdateMyProfile is the existence check before creation.
func (s *UserProfileService) CreateMyProfile(ctx *apicontext.ApiContext, params req.CreateMyProfileParams, callerPubkey string) error {

	parsed, event, err := s.validateMeta(ctx, params.Metadata, callerPubkey)
	if err != nil {
		return err
	}

	// 6605: do not create again if the user already exists
	exists, err := s.repo.ExistsByPubkey(ctx, params.Metadata.Pubkey)
	if err != nil {
		return xerror.WithCause(xerror.UserProfileUpsertFailure, fmt.Errorf("[USER_PROFILE][EXISTS_CHECK_FAILURE]: %w", err)) // database error (DB read failure)
	}
	if exists {
		return xerror.UserProfileAlreadyExists
	}

	return s.upsertAndPublish(ctx, params.Metadata, parsed, event)
}
