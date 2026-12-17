package service

import (
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
)

// GetSessionKeysService provides methods to retrieve session keys for a group
type GetSessionKeysService struct {
	groupBotRepo *repo.GroupBotRepo
}

// NewGetSessionKeysService creates a new instance of GetSessionKeysService
func NewGetSessionKeysService(repo *repo.GroupBotRepo) *GetSessionKeysService {
	return &GetSessionKeysService{
		groupBotRepo: repo,
	}
}

// GetSessionKeys retrieves all session keys for a group by group ID and member public key
func (s *GetSessionKeysService) GetSessionKeys(
	ctx *apicontext.ApiContext,
	groupID, memberPubkey string,
) ([]*ent.GroupMembership, int, error) {
	ctx.Trace()

	sessionKeys, err := s.groupBotRepo.QuerySessionKeysByGroupAndMember(ctx, groupID, memberPubkey)
	if err != nil {
		return nil, 500, xerror.WithCause(xerror.QueryGroupMembershipFailure, err)
	}

	if len(sessionKeys) == 0 {
		return nil, 0, nil
	}

	return sessionKeys, 0, nil
}

func (s *GetSessionKeysService) GetSessionKeysByGroup(
	ctx *apicontext.ApiContext,
	groupID, pubkey string,
) (res.GetSessionKeysResponse, int, error) {
	ctx.Trace()

	sessionKeys, err := s.groupBotRepo.QuerySessionKeys(ctx, groupID, pubkey)
	if err != nil {
		return res.GetSessionKeysResponse{}, 500, xerror.WithCause(xerror.QuerySessionKeysFailure, err)
	}

	resData := res.GetSessionKeysResponse{
		GroupID:     groupID,
		SessionKeys: sessionKeys,
	}

	return resData, 0, nil
}

func (s *GetSessionKeysService) GetSessionKeysAll(
	ctx *apicontext.ApiContext,
	pubkey string,
) (res.GetSessionKeysAllResponse, int, error) {
	ctx.Trace()

	allSessionKeys, err := s.groupBotRepo.QueryAllSessionKeysByMember(ctx, pubkey)
	if err != nil {
		return res.GetSessionKeysAllResponse{}, 500, xerror.WithCause(xerror.QueryGroupMembershipFailure, err)
	}

	if len(allSessionKeys) == 0 {
		return res.GetSessionKeysAllResponse{SessionKeysList: []res.GetSessionKeysResponse{}}, 0, nil
	}

	resData := res.GetSessionKeysAllResponse{
		SessionKeysList: allSessionKeys,
	}

	// Remove debug logging as we now have a more efficient implementation
	return resData, 0, nil
}

func (s *GetSessionKeysService) GetGenPubkeyByGroupId(
	ctx *apicontext.ApiContext,
	groupId string,
) (res.GetGenPubkeyByGroupId, int, error) {
	ctx.Trace()

	genPubkey, err := s.groupBotRepo.QueryGenPubkeyByGroupId(ctx, groupId)
	if err != nil {
		return res.GetGenPubkeyByGroupId{}, 500, xerror.WithCause(xerror.QueryGroupMembershipFailure, err)
	}

	if genPubkey == "" {
		return res.GetGenPubkeyByGroupId{}, 404, xerror.NoGenPubkeyFoundForGroup
	}

	resData := res.GetGenPubkeyByGroupId{
		GenPubkey: genPubkey,
	}

	return resData, 0, nil
}
