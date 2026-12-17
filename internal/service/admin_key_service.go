package service

import (
	"fmt"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/logmask"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
)

type AdminKeyService struct {
	adminKeyRepo *repo.AdminKeyRepo
	groupBotRepo *repo.GroupBotRepo
}

func NewAdminKeyService(adminKeyRepo *repo.AdminKeyRepo, groupBotRepo *repo.GroupBotRepo) *AdminKeyService {
	return &AdminKeyService{
		adminKeyRepo: adminKeyRepo,
		groupBotRepo: groupBotRepo,
	}
}

func (s *AdminKeyService) GetAdminKeys(
	ctx *apicontext.ApiContext,
	groupID, adminPubkey string,
) (res.GetAdminKeysResponse, int, error) {
	ctx.Trace()

	adminKeys, err := s.adminKeyRepo.QueryAdminKeys(ctx, groupID, adminPubkey)
	if err != nil {
		return res.GetAdminKeysResponse{}, 500, xerror.WithCause(xerror.QueryAdminKeysFailure, err)
	}

	resData := res.GetAdminKeysResponse{
		GroupID:   groupID,
		AdminKeys: adminKeys,
	}

	return resData, 0, nil
}

func (s *AdminKeyService) GetAdminKeysAll(
	ctx *apicontext.ApiContext,
	pubkey string,
) (res.GetAdminKeysAllResponse, int, error) {
	subCtx := ctx.Trace()
	logger := log.WithTraceIds(subCtx.GetTraceId(), subCtx.GetRootTraceId())

	groupIDs, err := s.groupBotRepo.QueryGroupIDsByMemberPubkey(subCtx, pubkey)
	if err != nil {
		return res.GetAdminKeysAllResponse{}, 500, xerror.WithCause(xerror.QueryGroupMembershipFailure,
			fmt.Errorf("[ADMIN_KEY_SERVICE][QUERY_GROUP_IDS_ERROR]: %w", err))
	}

	logger.Debugf("[ADMIN_KEY_SERVICE][GROUP_IDS_RESULT] pubkey=%s groupIDsCount=%d", logmask.Pubkey(pubkey), len(groupIDs))

	if len(groupIDs) == 0 {
		return res.GetAdminKeysAllResponse{AdminKeysList: []res.GetAdminKeysResponse{}}, 0, nil
	}

	var allAdminKeys []res.GetAdminKeysResponse
	// A group whose query fails is left out of the answer (existing behaviour); the failures are summarised below.
	failed := 0
	var firstErr error
	for _, groupID := range groupIDs {
		adminKeys, err := s.adminKeyRepo.QueryAdminKeys(subCtx, groupID, pubkey)
		if err != nil {
			logger.Debugf("[ADMIN_KEY_SERVICE][QUERY_ADMIN_KEYS_ERROR] groupID=%s: %s", groupID, log.SafeErr(err))
			if firstErr == nil {
				firstErr = err
			}
			failed++
			continue
		}

		if len(adminKeys) > 0 {
			allAdminKeys = append(allAdminKeys, res.GetAdminKeysResponse{
				GroupID:   groupID,
				AdminKeys: adminKeys,
			})
		}
	}

	resData := res.GetAdminKeysAllResponse{
		AdminKeysList: allAdminKeys,
	}

	if resData.AdminKeysList == nil {
		resData.AdminKeysList = []res.GetAdminKeysResponse{}
	}

	if failed > 0 {
		logger.Warnf("[ADMIN_KEY_SERVICE][QUERY_ADMIN_KEYS_ERROR] admin keys query failed for %d of %d groups (left out of the answer), pubkey=%s, first error: %s",
			failed, len(groupIDs), logmask.Pubkey(pubkey), log.SafeErr(firstErr))
	}
	logger.Debugf("[ADMIN_KEY_SERVICE][GET_ALL_COMPLETE] pubkey=%s totalResultGroups=%d", logmask.Pubkey(pubkey), len(resData.AdminKeysList))

	return resData, 0, nil
}
