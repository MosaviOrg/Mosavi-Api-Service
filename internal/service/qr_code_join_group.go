package service

import (
	"strconv"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/constant"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/crypto"
)

type QRCodeJoinGroupService struct {
	adminKeyRepo *repo.AdminKeyRepo
	groupBotRepo *repo.GroupBotRepo
	env          config.Env
	joinGuard    *JoinRateGuard
}

func NewQRCodeJoinGroupService(adminKeyRepo *repo.AdminKeyRepo, groupBotRepo *repo.GroupBotRepo, env config.Env, rds *infra.Redis) *QRCodeJoinGroupService {
	return &QRCodeJoinGroupService{
		groupBotRepo: groupBotRepo,
		adminKeyRepo: adminKeyRepo,
		env:          env,
		joinGuard:    newJoinRateGuard(env, rds),
	}
}

// validateJoinQRCodeCreatedAt checks createdAt of a QR code: an expired code (older than 7 days) and a code clearly ahead of
// the server time are both treated as expired (-12). The future limit stops an inviter from signing a QR code whose
// createdAt lies far in the future and therefore never expires.
func validateJoinQRCodeCreatedAt(createdAt, now int64) error {
	if createdAt <= 0 {
		return xerror.JoinGroupTimeError
	}
	if createdAt > now+constant.JoinQRCodeMaxFutureSkewSeconds {
		return xerror.JoinGroupTimeError
	}
	if now > createdAt+constant.JoinQRCodeTTLSeconds {
		return xerror.JoinGroupTimeError
	}
	return nil
}

// JoinGroupByQRCode allows a new member to join a group via QR code.
func (s *QRCodeJoinGroupService) JoinGroupByQRCode(
	ctx *apicontext.ApiContext,
	groupID string,
	createdAt int64,
	sharedPubkey string,
	sig string,
	newMemberPubkey string,
) (*res.GetSessionKeysResponse, int, error) {
	ctx.Trace()

	// Check if the QR code is expired (or createdAt is unreasonably far in the future)
	if err := validateJoinQRCodeCreatedAt(createdAt, time.Now().Unix()); err != nil {
		return nil, -12, err
	}

	// Rate limit: distinct groups one pubkey tries to join per hour. Checked before the group state and signature checks,
	// so failed attempts (wrong signature, unknown group) count as well and the endpoint cannot be used for bulk probing.
	if err := s.joinGuard.Check(ctx, groupID, newMemberPubkey); err != nil {
		return nil, -16, err
	}

	// Check if approval is required
	isApprovalRequired, err := s.groupBotRepo.IsJoinApprovalRequired(ctx, groupID)
	if err != nil {
		return nil, -12, xerror.WithCause(xerror.JoinGroupGetApprovalError, err)
	}
	if isApprovalRequired {
		return nil, -11, xerror.GroupApprovalRequiredError
	}

	// Check if the inviter is a member
	isMember, err := s.groupBotRepo.IsMemberOfGroup(ctx, groupID, sharedPubkey)
	if err != nil {
		return nil, -12, xerror.WithCause(xerror.JoinGroupGetMemberError, err)
	}
	if !isMember {
		return nil, -12, xerror.JoinGroupIsNotMemberError
	}

	// Verify the signature
	message := groupID + strconv.FormatInt(createdAt, 10)
	messageHash := crypto.Hash(message)
	valid, err := crypto.VerifySignature(sharedPubkey, messageHash, sig)
	if err != nil || !valid {
		return nil, -12, xerror.JoinGroupSigVerifyError
	}

	// Check if newMemberPubkey is already a member
	isAlreadyMember, err := s.groupBotRepo.IsMemberOfGroup(ctx, groupID, newMemberPubkey)
	if err != nil {
		return nil, -12, xerror.WithCause(xerror.JoinGroupGetMemberError, err)
	}

	if !isAlreadyMember && s.env.Basic.GroupMemberLimit > 0 {
		currentMemberCount, err := s.groupBotRepo.CountCurrentMembersByGroupID(ctx, groupID)
		if err != nil {
			return nil, -12, xerror.WithCause(xerror.JoinGroupGetMemberError, err)
		}
		if currentMemberCount >= s.env.Basic.GroupMemberLimit {
			return nil, -12, xerror.JoinGroupMemberLimitError
		}
	}

	if err := s.groupBotRepo.EnsureGroupCurrentMembersInitialized(ctx, groupID); err != nil {
		return nil, -12, xerror.OtherJoinGroupError
	}

	// If member is not already in the group, add them
	if !isAlreadyMember {
		inviterSessionKey, err := s.groupBotRepo.GetLatestSessionKeyForMember(ctx, groupID, sharedPubkey)
		if err != nil {
			return nil, -12, xerror.WithCause(xerror.JoinGroupGetKeyError, err)
		}

		newMembership := &ent.GroupMembership{}
		if inviterSessionKey.DecryptType == 0 {

			newMembership = &ent.GroupMembership{
				GroupID:             groupID,
				EventID:             inviterSessionKey.EventID,
				MemberPubkey:        newMemberPubkey,
				EncryptedSessionKey: inviterSessionKey.EncryptedSessionKey,
				AdminPubkey:         sharedPubkey,
				GenPubkey:           inviterSessionKey.GenPubkey,
				Latest:              true,
				DecryptType:         1,
				CreatedAt:           inviterSessionKey.CreatedAt,
				InsertedAt:          time.Now(),
			}
		} else {
			newMembership = &ent.GroupMembership{
				GroupID:             groupID,
				EventID:             inviterSessionKey.EventID,
				MemberPubkey:        newMemberPubkey,
				EncryptedSessionKey: inviterSessionKey.EncryptedSessionKey,
				AdminPubkey:         inviterSessionKey.AdminPubkey,
				GenPubkey:           inviterSessionKey.GenPubkey,
				Latest:              true,
				DecryptType:         1,
				CreatedAt:           inviterSessionKey.CreatedAt,
				InsertedAt:          time.Now(),
			}
		}

		err = s.groupBotRepo.AddMemberToGroup(ctx, newMembership)
		if err != nil {
			if ent.IsConstraintError(err) {
				// If a unique constraint conflict occurs, update latest to true
				err = s.groupBotRepo.UpdateLatestToTrue(ctx, groupID, newMemberPubkey)
				if err != nil {
					return nil, -12, xerror.WithCause(xerror.OtherJoinGroupError, err)
				}
			} else {
				return nil, -12, xerror.OtherJoinGroupError
			}
		}
	}

	if err := s.groupBotRepo.UpsertGroupCurrentMember(ctx, groupID, newMemberPubkey); err != nil {
		return nil, -12, xerror.OtherJoinGroupError
	}

	// Retrieve all the session keys for this member in this group
	memberships, err := s.groupBotRepo.QuerySessionKeysByGroupAndMember(ctx, groupID, newMemberPubkey)
	if err != nil {
		return nil, -12, xerror.WithCause(xerror.OtherJoinGroupError, err)
	}

	// Build the session keys from the memberships
	var sessionKeys []res.SessionKeyInfo
	for _, membership := range memberships {
		sessionKeys = append(sessionKeys, res.SessionKeyInfo{
			EncryptPubkey: membership.AdminPubkey,
			SessionKey:    membership.EncryptedSessionKey,
			CreatedAt:     membership.CreatedAt.Unix(),
			DecryptType:   membership.DecryptType,
		})
	}

	// Prepare the response data
	resData := res.GetSessionKeysResponse{
		GroupID:     groupID,
		SessionKeys: sessionKeys,
	}

	return &resData, 0, nil
}

func (s *QRCodeJoinGroupService) LeaveGroup(
	ctx *apicontext.ApiContext,
	groupID string,
	pubkey string,
) (int, error) {
	ctx.Trace()

	// Check whether the user is the group owner
	isOwner, err := s.adminKeyRepo.IsGroupOwner(ctx, groupID, pubkey)
	if err != nil {
		return 0, nil
	}
	if isOwner {
		return -13, xerror.LeaveGroupOwnerError
	}

	// Change the records whose latest is true to false
	err = s.groupBotRepo.LeaveGroup(ctx, groupID, pubkey)
	if err != nil {
		return -12, xerror.WithCause(xerror.OtherJoinGroupError, err)
	}

	return 0, nil
}
