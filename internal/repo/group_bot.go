package repo

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent/groupapprovalstatus"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent/groupcurrentmember"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent/groupmembership"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	modelGorm "github.com/MosaviOrg/Mosavi-Api-Service/internal/model/gorm"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/logmask"
	"gorm.io/gorm"
)

// GroupBotRepo provides methods to interact with the GroupMembership data
type GroupBotRepo struct {
	db          *infra.MossDBClient
	mossGroupDB *infra.MossGroupDBClient
}

// NewGroupBotRepo creates a new instance of GroupBotRepo
func NewGroupBotRepo(
	db *infra.MossDBClient,
	mossGroupDB *infra.MossGroupDBClient,
) *GroupBotRepo {
	return &GroupBotRepo{
		db:          db,
		mossGroupDB: mossGroupDB,
	}
}

// QueryGroupIDsByMemberPubkey retrieves all group IDs associated with a given member public key.
func (repo *GroupBotRepo) QueryGroupIDsByMemberPubkey(
	ctx *apicontext.ApiContext,
	memberPubkey string,
) ([]string, error) {
	ctx.Trace()

	if repo.mossGroupDB != nil && repo.mossGroupDB.DB != nil {
		var groupIDs []string
		if err := repo.mossGroupDB.DB.WithContext(ctx).
			Model(&modelGorm.GroupMember{}).
			Where("member_pubkey = ? AND left_at IS NULL", memberPubkey).
			Distinct().
			Pluck("group_id", &groupIDs).Error; err == nil && len(groupIDs) > 0 {
			return groupIDs, nil
		} else {
			logGroupDBFallback(ctx, err, "group IDs", "member="+logmask.Pubkey(memberPubkey))
		}
	}

	if repo.db == nil || repo.db.Client == nil {
		log.Debugf("repo.db.Client is nil")
		return nil, fmt.Errorf("database client is not initialized")
	}

	groupIDs, err := repo.db.Client.GroupMembership.
		Query().
		Where(
			groupmembership.MemberPubkeyEQ(memberPubkey),
		).
		GroupBy(groupmembership.FieldGroupID).
		Strings(ctx)
	if err != nil {
		log.Debugf("Failed to query group IDs by member public key: %v", err)
		return nil, err
	}

	return groupIDs, nil
}

// QueryGroupMembersByGroupID retrieves all members associated with a given group ID in group_current_members table.
// if there's no record in group_current_members table, use old logic to query from group_membership table.
func (repo *GroupBotRepo) QueryGroupMembersByGroupID(
	ctx *apicontext.ApiContext,
	groupID string,
) ([]string, error) {
	ctx.Trace()

	if repo.mossGroupDB != nil && repo.mossGroupDB.DB != nil {
		var members []string
		if err := repo.mossGroupDB.DB.WithContext(ctx).
			Model(&modelGorm.GroupMember{}).
			Where("group_id = ? AND left_at IS NULL", groupID).
			Distinct().
			Pluck("member_pubkey", &members).Error; err == nil && len(members) > 0 {
			return members, nil
		} else {
			logGroupDBFallback(ctx, err, "group members", "groupID="+groupID)
		}
	}

	if repo.db == nil || repo.db.Client == nil {
		log.Debugf("repo.db.Client is nil")
		return nil, fmt.Errorf("database client is not initialized")
	}

	if repo.db.Client.GroupCurrentMember != nil {
		memberPubkeys, err := repo.db.Client.GroupCurrentMember.
			Query().
			Where(
				groupcurrentmember.GroupIDEQ(groupID),
			).
			Select(groupcurrentmember.FieldMemberPubkey).
			Strings(ctx)
		if err == nil && len(memberPubkeys) > 0 {
			return memberPubkeys, nil
		}
	}

	// Fallback to old logic if no records found in group_current_members table
	memberPubkeys, err := repo.db.Client.GroupMembership.
		Query().
		Where(
			groupmembership.GroupIDEQ(groupID),
			groupmembership.LatestEQ(true),
		).
		GroupBy(groupmembership.FieldMemberPubkey).
		Strings(ctx)
	if err != nil {
		log.Debugf("Failed to query group members by group ID: %v", err)
		return nil, err
	}

	return memberPubkeys, nil
}

// CountCurrentMembersByGroupID returns the number of members with latest=true for a group.
func (repo *GroupBotRepo) CountCurrentMembersByGroupID(
	ctx *apicontext.ApiContext,
	groupID string,
) (int, error) {
	ctx.Trace()

	if repo.db == nil || repo.db.Client == nil {
		log.Debugf("repo.db.Client is nil")
		return 0, fmt.Errorf("database client is not initialized")
	}

	count, err := repo.db.Client.GroupCurrentMember.
		Query().
		Where(
			groupcurrentmember.GroupIDEQ(groupID),
		).
		Count(ctx)
	if err != nil {
		log.Debugf("Failed to count latest members for group %s: %v", groupID, err)
		return 0, err
	}

	return count, nil
}

func (repo *GroupBotRepo) QuerySessionKeys(
	ctx *apicontext.ApiContext,
	groupID, pubkey string,
) ([]res.SessionKeyInfo, error) {
	ctx.Trace()

	if repo.db == nil || repo.db.Client == nil {
		log.Debugf("repo.db.Client is nil")
		return nil, fmt.Errorf("database client is not initialized")
	}

	sessionKeys, err := repo.db.Client.GroupMembership.
		Query().
		Where(
			groupmembership.GroupIDEQ(groupID),
			groupmembership.MemberPubkeyEQ(pubkey),
		).
		Order(ent.Desc(groupmembership.FieldCreatedAt)).
		All(ctx)
	if err != nil {
		log.Debugf("Failed to query session keys: %v", err)
		return nil, err
	}

	var sessionKeyInfos []res.SessionKeyInfo
	for _, sk := range sessionKeys {
		sessionKeyInfos = append(sessionKeyInfos, res.SessionKeyInfo{
			EncryptPubkey: sk.AdminPubkey,
			SessionKey:    sk.EncryptedSessionKey,
			CreatedAt:     sk.CreatedAt.Unix(),
			DecryptType:   sk.DecryptType,
		})
	}

	return sessionKeyInfos, nil
}

// QuerySessionKeysByGroupAndMember retrieves all historical session keys for a member in a specific group.
func (repo *GroupBotRepo) QuerySessionKeysByGroupAndMember(
	ctx *apicontext.ApiContext,
	groupID, memberPubkey string,
) ([]*ent.GroupMembership, error) {
	ctx.Trace()

	memberships, err := repo.db.Client.GroupMembership.
		Query().
		Where(
			groupmembership.GroupIDEQ(groupID),
			groupmembership.MemberPubkeyEQ(memberPubkey),
		).
		All(ctx)
	if err != nil {
		log.Debugf("Failed to query session keys by group and member: %v", err)
		return nil, err
	}

	return memberships, nil
}

// IsMemberOfGroup checks if a given public key is a member of a specific group.
func (repo *GroupBotRepo) IsMemberOfGroup(ctx *apicontext.ApiContext, groupID, memberPubkey string) (bool, error) {
	ctx.Trace()

	if repo.db == nil || repo.db.Client == nil {
		log.Debugf("repo.db.Client is nil")
		return false, fmt.Errorf("database client is not initialized")
	}

	if repo.db.Client.GroupCurrentMember != nil {
		hasSnapshot, err := repo.db.Client.GroupCurrentMember.
			Query().
			Where(groupcurrentmember.GroupIDEQ(groupID)).
			Exist(ctx)
		if err != nil {
			groupDBFallbacks.Warnf(log.WithTraceIds(ctx.GetTraceId(), ctx.GetRootTraceId()),
				"failed to check the current member snapshot, using group_membership, groupID=%s: %s", groupID, log.SafeErr(err))
		} else if !hasSnapshot {
			if err := repo.EnsureGroupCurrentMembersInitialized(ctx, groupID); err != nil {
				groupDBFallbacks.Warnf(log.WithTraceIds(ctx.GetTraceId(), ctx.GetRootTraceId()),
					"failed to backfill group_current_members, groupID=%s: %s", groupID, log.SafeErr(err))
			}
			hasSnapshot, err = repo.db.Client.GroupCurrentMember.
				Query().
				Where(groupcurrentmember.GroupIDEQ(groupID)).
				Exist(ctx)
			if err != nil {
				groupDBFallbacks.Warnf(log.WithTraceIds(ctx.GetTraceId(), ctx.GetRootTraceId()),
					"failed to re-check the current member snapshot, using group_membership, groupID=%s: %s", groupID, log.SafeErr(err))
			}
		}
		if hasSnapshot {
			exists, err := repo.db.Client.GroupCurrentMember.
				Query().
				Where(
					groupcurrentmember.GroupIDEQ(groupID),
					groupcurrentmember.MemberPubkeyEQ(memberPubkey),
				).
				Exist(ctx)
			if err != nil {
				log.Debugf("Failed to check group_current_member for group %s member %s: %v", groupID, logmask.Pubkey(memberPubkey), err)
				return false, err
			}
			return exists, nil
		}
	}

	count, err := repo.db.Client.GroupMembership.
		Query().
		Where(
			groupmembership.GroupIDEQ(groupID),
			groupmembership.MemberPubkeyEQ(memberPubkey),
			groupmembership.LatestEQ(true),
		).
		Count(ctx)
	if err != nil {
		log.Debugf("Failed to check if pubkey %s is a member of group %s: %v", logmask.Pubkey(memberPubkey), groupID, err)
		return false, err
	}

	return count > 0, nil
}

// IsJoinApprovalRequired checks if a group requires approval for new members.
func (repo *GroupBotRepo) IsJoinApprovalRequired(ctx *apicontext.ApiContext, groupID string) (bool, error) {
	ctx.Trace()

	if repo.db == nil || repo.db.Client == nil {
		log.Debugf("repo.db.Client is nil")
		return true, fmt.Errorf("database client is not initialized")
	}

	approvalStatus, err := repo.db.Client.GroupApprovalStatus.
		Query().
		Where(groupapprovalstatus.GroupIDEQ(groupID)).
		Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return true, nil
		}
		log.Debugf("Failed to query approval status for group %s: %v", groupID, err)
		return true, err
	}

	return approvalStatus.IsJoinApprovalRequired, nil
}

// IsGroupDisbanded checks if a group has been disbanded.
func (repo *GroupBotRepo) IsGroupDisbanded(ctx *apicontext.ApiContext, groupID string) (bool, error) {
	ctx.Trace()

	if repo.db == nil || repo.db.Client == nil {
		log.Debugf("repo.db.Client is nil")
		return false, fmt.Errorf("database client is not initialized")
	}
	disbandedStatus, err := repo.db.Client.GroupApprovalStatus.
		Query().
		Where(groupapprovalstatus.GroupIDEQ(groupID)).
		Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return false, nil
		}
		log.Debugf("Failed to query disbanded status for group %s: %v", groupID, err)
		return false, err
	}
	return disbandedStatus.IsDissolved, nil
}

// GetLatestSessionKeyForMember retrieves the latest session key record for a member in a specific group.
func (repo *GroupBotRepo) GetLatestSessionKeyForMember(ctx *apicontext.ApiContext, groupID, memberPubkey string) (*ent.GroupMembership, error) {
	ctx.Trace()

	if repo.db == nil || repo.db.Client == nil {
		log.Debugf("repo.db.Client is nil")
		return nil, fmt.Errorf("database client is not initialized")
	}

	membership, err := repo.db.Client.GroupMembership.
		Query().
		Where(
			groupmembership.GroupIDEQ(groupID),
			groupmembership.MemberPubkeyEQ(memberPubkey),
			groupmembership.LatestEQ(true),
		).
		Only(ctx)
	if err != nil {
		log.Debugf("Failed to retrieve latest session key for member %s in group %s: %v", logmask.Pubkey(memberPubkey), groupID, err)
		return nil, err
	}

	return membership, nil
}

// AddMemberToGroup adds a new member to a group by inserting a GroupMembership record.
func (repo *GroupBotRepo) AddMemberToGroup(ctx *apicontext.ApiContext, membership *ent.GroupMembership) error {
	ctx.Trace()

	if repo.db == nil || repo.db.Client == nil {
		log.Debugf("repo.db.Client is nil")
		return fmt.Errorf("database client is not initialized")
	}

	_, err := repo.db.Client.GroupMembership.
		Create().
		SetGroupID(membership.GroupID).
		SetEventID(membership.EventID).
		SetMemberPubkey(membership.MemberPubkey).
		SetEncryptedSessionKey(membership.EncryptedSessionKey).
		SetAdminPubkey(membership.AdminPubkey).
		SetGenPubkey(membership.GenPubkey).
		SetLatest(membership.Latest).
		SetDecryptType(membership.DecryptType).
		SetCreatedAt(membership.CreatedAt).
		SetInsertedAt(membership.InsertedAt).
		Save(ctx)
	if err != nil {
		log.Debugf("Failed to insert membership for member %s in group %s: %v", logmask.Pubkey(membership.MemberPubkey), membership.GroupID, err)
		return err
	}

	return nil
}

func (repo *GroupBotRepo) LeaveGroup(ctx *apicontext.ApiContext, groupID, pubkey string) error {
	ctx.Trace()

	if repo.db == nil || repo.db.Client == nil {
		log.Debugf("repo.db.Client is nil")
		return fmt.Errorf("database client is not initialized")
	}

	_, err := repo.db.Client.GroupMembership.
		Update().
		Where(
			groupmembership.GroupIDEQ(groupID),
			groupmembership.MemberPubkeyEQ(pubkey),
			groupmembership.LatestEQ(true),
		).
		SetLatest(false).
		Save(ctx)
	if err != nil {
		log.Debugf("Failed to update membership for pubkey %s in group %s: %v", logmask.Pubkey(pubkey), groupID, err)
		return err
	}

	if err := repo.RemoveGroupCurrentMember(ctx, groupID, pubkey); err != nil {
		return err
	}

	return nil
}

func (repo *GroupBotRepo) UpdateLatestToTrue(ctx *apicontext.ApiContext, groupID, memberPubkey string) error {
	ctx.Trace()

	if repo.db == nil || repo.db.Client == nil {
		log.Debugf("repo.db.Client is nil")
		return fmt.Errorf("database client is not initialized")
	}

	_, err := repo.db.Client.GroupMembership.
		Update().
		Where(
			groupmembership.GroupIDEQ(groupID),
			groupmembership.MemberPubkeyEQ(memberPubkey),
			groupmembership.LatestEQ(false),
		).
		SetLatest(true).
		Save(ctx)
	if err != nil {
		log.Debugf("Failed to update latest to true for member %s in group %s: %v", logmask.Pubkey(memberPubkey), groupID, err)
		return err
	}

	return nil
}

// EnsureGroupCurrentMembersInitialized backfills group_current_members with the latest snapshot for the group.
func (repo *GroupBotRepo) EnsureGroupCurrentMembersInitialized(ctx *apicontext.ApiContext, groupID string) error {
	ctx.Trace()

	if repo.db == nil || repo.db.Client == nil {
		log.Debugf("repo.db.Client is nil")
		return fmt.Errorf("database client is not initialized")
	}

	if repo.db.Client.GroupCurrentMember == nil {
		return nil
	}

	exists, err := repo.db.Client.GroupCurrentMember.
		Query().
		Where(groupcurrentmember.GroupIDEQ(groupID)).
		Exist(ctx)
	if err != nil {
		log.Debugf("Failed to check existing current members for group %s: %v", groupID, err)
		return err
	}
	if exists {
		return nil
	}

	memberships, err := repo.db.Client.GroupMembership.
		Query().
		Where(
			groupmembership.GroupIDEQ(groupID),
			groupmembership.LatestEQ(true),
		).
		All(ctx)
	if err != nil {
		log.Debugf("Failed to fetch latest members for group %s: %v", groupID, err)
		return err
	}
	if len(memberships) == 0 {
		return nil
	}

	builders := make([]*ent.GroupCurrentMemberCreate, 0, len(memberships))
	for _, membership := range memberships {
		builders = append(builders,
			repo.db.Client.GroupCurrentMember.
				Create().
				SetGroupID(groupID).
				SetMemberPubkey(membership.MemberPubkey).
				SetCreatedAt(membership.CreatedAt).
				SetUpdatedAt(time.Now()),
		)
	}

	err = repo.db.Client.GroupCurrentMember.
		CreateBulk(builders...).
		OnConflictColumns(groupcurrentmember.FieldGroupID, groupcurrentmember.FieldMemberPubkey).
		DoNothing().
		Exec(ctx)
	if err != nil && !ent.IsConstraintError(err) {
		log.Debugf("Failed to backfill current members for group %s: %v", groupID, err)
		return err
	}

	return nil
}

// UpsertGroupCurrentMember ensures a member exists in group_current_members for a group.
func (repo *GroupBotRepo) UpsertGroupCurrentMember(ctx *apicontext.ApiContext, groupID, memberPubkey string) error {
	ctx.Trace()

	if repo.db == nil || repo.db.Client == nil {
		log.Debugf("repo.db.Client is nil")
		return fmt.Errorf("database client is not initialized")
	}

	if repo.db.Client.GroupCurrentMember == nil {
		return nil
	}

	membership, err := repo.db.Client.GroupMembership.
		Query().
		Where(
			groupmembership.GroupIDEQ(groupID),
			groupmembership.MemberPubkeyEQ(memberPubkey),
			groupmembership.LatestEQ(true),
		).
		Order(ent.Desc(groupmembership.FieldCreatedAt)).
		First(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			log.WithTraceIds(ctx.GetTraceId(), ctx.GetRootTraceId()).
				Warnf("latest membership not found when syncing group_current_members, groupID=%s member=%s", groupID, logmask.Pubkey(memberPubkey))
			return nil
		}
		log.Debugf("Failed to fetch latest membership for group %s member %s: %v", groupID, logmask.Pubkey(memberPubkey), err)
		return err
	}

	err = repo.db.Client.GroupCurrentMember.
		Create().
		SetGroupID(groupID).
		SetMemberPubkey(memberPubkey).
		SetCreatedAt(membership.CreatedAt).
		SetUpdatedAt(time.Now()).
		OnConflictColumns(groupcurrentmember.FieldGroupID, groupcurrentmember.FieldMemberPubkey).
		DoNothing().
		Exec(ctx)
	if err != nil {
		if err == sql.ErrNoRows || ent.IsConstraintError(err) {
			return nil
		}
		log.Debugf("Failed to upsert current member %s for group %s: %v", logmask.Pubkey(memberPubkey), groupID, err)
		return err
	}

	return nil
}

// RemoveGroupCurrentMember deletes the snapshot entry for a member when they leave a group.
func (repo *GroupBotRepo) RemoveGroupCurrentMember(ctx *apicontext.ApiContext, groupID, memberPubkey string) error {
	ctx.Trace()

	if repo.db == nil || repo.db.Client == nil {
		log.Debugf("repo.db.Client is nil")
		return fmt.Errorf("database client is not initialized")
	}

	if repo.db.Client.GroupCurrentMember == nil {
		return nil
	}

	_, err := repo.db.Client.GroupCurrentMember.
		Delete().
		Where(
			groupcurrentmember.GroupIDEQ(groupID),
			groupcurrentmember.MemberPubkeyEQ(memberPubkey),
		).
		Exec(ctx)
	if err != nil {
		log.Debugf("Failed to delete current member %s for group %s: %v", logmask.Pubkey(memberPubkey), groupID, err)
		return err
	}

	return nil
}

// QueryAllSessionKeysByMember retrieves all session keys for a member across all groups in one query
func (repo *GroupBotRepo) QueryAllSessionKeysByMember(
	ctx *apicontext.ApiContext,
	memberPubkey string,
) ([]res.GetSessionKeysResponse, error) {
	ctx.Trace()

	if repo.db == nil || repo.db.Client == nil {
		log.Debugf("repo.db.Client is nil")
		return nil, fmt.Errorf("database client is not initialized")
	}

	// Get all records in one query
	records, err := repo.db.Client.GroupMembership.
		Query().
		Where(
			groupmembership.MemberPubkeyEQ(memberPubkey),
		).
		Order(ent.Asc(groupmembership.FieldGroupID)).
		Order(ent.Desc(groupmembership.FieldCreatedAt)).
		All(ctx)
	if err != nil {
		log.Debugf("Failed to query all session keys: %v", err)
		return nil, err
	}

	// Group records by group_id
	groupMap := make(map[string][]res.SessionKeyInfo)
	for _, record := range records {
		keyInfo := res.SessionKeyInfo{
			EncryptPubkey: record.AdminPubkey,
			SessionKey:    record.EncryptedSessionKey,
			CreatedAt:     record.CreatedAt.Unix(),
			DecryptType:   record.DecryptType,
		}
		groupMap[record.GroupID] = append(groupMap[record.GroupID], keyInfo)
	}

	// Convert map to slice
	var result []res.GetSessionKeysResponse
	for groupID, sessions := range groupMap {
		result = append(result, res.GetSessionKeysResponse{
			GroupID:     groupID,
			SessionKeys: sessions,
		})
	}

	return result, nil
}

func (repo *GroupBotRepo) QueryGenPubkeyByGroupId(ctx *apicontext.ApiContext, groupID string) (string, error) {
	ctx.Trace()

	if repo.mossGroupDB != nil && repo.mossGroupDB.DB != nil {
		genPubkey, err := repo.queryGenPubkeyFromGroupDB(ctx, groupID)
		if err == nil && genPubkey != "" {
			return genPubkey, nil
		}
		logGroupDBFallback(ctx, err, "gen pubkey", "groupID="+groupID)
	}

	if repo.db == nil || repo.db.Client == nil {
		log.Debugf("repo.db.Client is nil")
		return "", fmt.Errorf("database client is not initialized")
	}

	genPubkey, err := repo.db.Client.GroupMembership.
		Query().
		Where(
			groupmembership.GroupIDEQ(groupID),
			groupmembership.LatestEQ(true),
		).
		Select(groupmembership.FieldGenPubkey).
		First(ctx)
	if err != nil {
		log.Debugf("Failed to query gen pubkey by group ID: %v", err)
		return "", err
	}

	return genPubkey.GenPubkey, nil
}

func (repo *GroupBotRepo) queryGenPubkeyFromGroupDB(ctx *apicontext.ApiContext, groupID string) (string, error) {
	tableName := getGroupChangeLogTableName(groupID)
	var row modelGorm.GroupChangeLog
	if err := repo.mossGroupDB.DB.WithContext(ctx).
		Table(tableName).
		Select("gen_pubkey").
		Where("group_id = ? AND change_type = ? AND gen_pubkey <> ''", groupID, "genkey").
		Order("ver DESC").
		First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", nil
		}
		return "", err
	}
	if row.GenPubkey == nil {
		return "", nil
	}
	return *row.GenPubkey, nil
}

func getGroupChangeLogTableName(groupID string) string {
	if groupID == "" {
		return "group_change_log_0"
	}
	firstChar := strings.ToLower(string(groupID[0]))
	if (firstChar >= "0" && firstChar <= "9") || (firstChar >= "a" && firstChar <= "z") {
		return "group_change_log_" + firstChar
	}
	return "group_change_log_0"
}

// groupDBFallbacks bounds the WARN lines of failed mosavi-groups queries that fall back to the moss db (one per minute,
// the rest at DEBUG): while that database is unreachable every request falls back.
var groupDBFallbacks = log.NewLimiter(time.Minute)

// logGroupDBFallback records why a mosavi-groups query fell back to the moss db: a query error at (rate-limited) WARN,
// an empty result (a group or member not migrated yet, a common case) at DEBUG.
func logGroupDBFallback(ctx *apicontext.ApiContext, err error, what, id string) {
	logger := log.WithTraceIds(ctx.GetTraceId(), ctx.GetRootTraceId())
	if err != nil {
		groupDBFallbacks.Warnf(logger, "failed to query mosavi-groups %s, falling back to the moss db, %s: %s", what, id, log.SafeErr(err))
		return
	}
	logger.Debugf("no %s in mosavi-groups, falling back to the moss db, %s", what, id)
}
