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

// groupMembersReader is the queries GetGroupMembersService uses (implemented by *repo.GroupBotRepo, replaceable in unit tests)
type groupMembersReader interface {
	IsGroupDisbanded(ctx *apicontext.ApiContext, groupID string) (bool, error)
	QueryGroupMembersByGroupID(ctx *apicontext.ApiContext, groupID string) ([]string, error)
}

// GetGroupMembersService provides methods to get group members
type GetGroupMembersService struct {
	groupBotRepo groupMembersReader
	env          config.Env
}

// NewGetGroupMembersService creates a new instance of GetGroupMembersService
func NewGetGroupMembersService(repo *repo.GroupBotRepo, env config.Env) *GetGroupMembersService {
	return &GetGroupMembersService{
		groupBotRepo: repo,
		env:          env,
	}
}

func (s *GetGroupMembersService) IsGroupDissolved(
	ctx *apicontext.ApiContext,
	groupID string,
) (bool, int, error) {
	ctx.Trace()

	isDissolved, err := s.groupBotRepo.IsGroupDisbanded(ctx, groupID)
	if err != nil {
		return false, 0, nil
	}
	return isDissolved, 0, nil
}

// GetGroupMembersForCaller is the group member query with a caller check.
//
// caller is the Pubkey header the gateway verified. Trusted backend services (see config.Env.IsTrustedServicePubkey)
// are not checked for membership and behave as before; every other caller must be a current member of the group,
// otherwise GroupQueryForbidden is returned. Non-members always get the same error: a missing, disbanded or empty group
// is not distinguished, so the endpoint cannot be used to probe the state of a group.
func (s *GetGroupMembersService) GetGroupMembersForCaller(
	ctx *apicontext.ApiContext,
	groupID string,
	caller string,
) ([]string, int, error) {
	ctx.Trace()

	caller = strings.TrimSpace(caller)
	if !isHexPubkey(caller) {
		return nil, 0, xerror.InvalidRequestHeaderError
	}
	if s.env.IsTrustedServicePubkey(caller) {
		return s.GetGroupMembers(ctx, groupID)
	}

	members, err := s.groupBotRepo.QueryGroupMembersByGroupID(ctx, groupID)
	if err != nil {
		return nil, 500, xerror.WithCause(xerror.QueryGroupMembershipFailure, err)
	}
	if !containsPubkey(members, caller) {
		return nil, 0, xerror.WithCause(xerror.GroupQueryForbidden, fmt.Errorf("group members query rejected: caller is not a member, caller=%s groupID=%s", logmask.Pubkey(caller), groupID))
	}

	return s.GetGroupMembers(ctx, groupID)
}

// GetGroupMembers retrieves the members of a group based on the group ID (no caller check; only for paths that are already authorized)
func (s *GetGroupMembersService) GetGroupMembers(
	ctx *apicontext.ApiContext,
	groupID string,
) ([]string, int, error) {
	ctx.Trace()

	// if group is disbanded, return blank members list
	isDissolved, _, _ := s.IsGroupDissolved(ctx, groupID)
	if isDissolved {
		return []string{}, 0, nil
	}

	groupMembers, err := s.groupBotRepo.QueryGroupMembersByGroupID(ctx, groupID)
	if err != nil {
		return nil, 500, xerror.WithCause(xerror.QueryGroupMembershipFailure, err)
	}

	if len(groupMembers) == 0 {
		return nil, 404, xerror.NoMembersFound
	}

	return groupMembers, 0, nil
}

// containsPubkey reports whether list contains pubkey (case-insensitive)
func containsPubkey(list []string, pubkey string) bool {
	for _, v := range list {
		if strings.EqualFold(strings.TrimSpace(v), pubkey) {
			return true
		}
	}
	return false
}
