package service

import (
	"fmt"
	"strings"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/logmask"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
)

// userGroupIDsReader is the query GetUserGroupIDsService uses (implemented by *repo.GroupBotRepo, replaceable in unit tests)
type userGroupIDsReader interface {
	QueryGroupIDsByMemberPubkey(ctx *apicontext.ApiContext, memberPubkey string) ([]string, error)
}

// GetUserGroupIDsService provides methods to get user group IDs
type GetUserGroupIDsService struct {
	groupBotRepo userGroupIDsReader
	env          config.Env
}

// NewGetUserGroupIDsService creates a new instance of GetUserGroupIDsService
func NewGetUserGroupIDsService(repo *repo.GroupBotRepo, env config.Env) *GetUserGroupIDsService {
	return &GetUserGroupIDsService{
		groupBotRepo: repo,
		env:          env,
	}
}

// GetUserGroupIDsForCaller is the "groups of a user" query with a caller check (GET /api/v1/group/user_groups?pubkey=).
//
// caller is the Pubkey header the gateway verified. Only the caller's own groups may be queried (target equals caller,
// case-insensitive), unless the caller is a trusted backend service (see config.Env.IsTrustedServicePubkey).
func (s *GetUserGroupIDsService) GetUserGroupIDsForCaller(
	ctx *apicontext.ApiContext,
	target string,
	caller string,
) ([]string, int, error) {
	ctx.Trace()

	caller = strings.TrimSpace(caller)
	target = strings.TrimSpace(target)
	if !isHexPubkey(caller) {
		return nil, 0, xerror.InvalidRequestHeaderError
	}
	if !strings.EqualFold(target, caller) && !s.env.IsTrustedServicePubkey(caller) {
		return nil, 0, xerror.WithCause(xerror.GroupQueryForbidden, fmt.Errorf("user groups query rejected: caller may query only itself, caller=%s target=%s", logmask.Pubkey(caller), logmask.Pubkey(target)))
	}
	return s.GetUserGroupIDs(ctx, target)
}

// GetUserGroupIDs retrieves the group IDs associated with a user based on their public key (no caller check)
func (s *GetUserGroupIDsService) GetUserGroupIDs(
	ctx *apicontext.ApiContext,
	pubkey string,
) ([]string, int, error) {
	ctx.Trace()

	groupIDs, err := s.groupBotRepo.QueryGroupIDsByMemberPubkey(ctx, pubkey)
	if err != nil {
		return nil, 500, xerror.WithCause(xerror.QueryGroupMembershipFailure, err)
	}

	if len(groupIDs) == 0 {
		return nil, 404, xerror.NoGroupsFoundForUser
	}

	return groupIDs, 0, nil
}
