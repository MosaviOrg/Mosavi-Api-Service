package service

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/logmask"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
)

// ephemeralConfigStore is the config storage used by ChatEphemeralConfigService (implemented by *repo.ChatEphemeralConfigRepo, replaceable in unit tests)
type ephemeralConfigStore interface {
	QueryConfig(ctx *apicontext.ApiContext, chatType, chatId string) (*res.EphemeralConfig, error)
	CreateOrUpdateConfig(ctx *apicontext.ApiContext, chatType, chatId string, enabled bool, ttlSecs int64) (*res.EphemeralConfig, error)
	QueryGroupBurnAfterRead(ctx *apicontext.ApiContext, groupID string) (*res.EphemeralConfig, error)
	GroupExistsInMosaviGroups(ctx *apicontext.ApiContext, groupID string) (bool, error)
}

// groupOwnerChecker legacy-group owner check (implemented by *repo.AdminKeyRepo, replaceable in unit tests)
type groupOwnerChecker interface {
	IsGroupOwner(ctx *apicontext.ApiContext, groupID, pubkey string) (bool, error)
}

// groupMemberLister lists the current members of a group, migrated or legacy (implemented by *repo.GroupBotRepo,
// replaceable in unit tests)
type groupMemberLister interface {
	QueryGroupMembersByGroupID(ctx *apicontext.ApiContext, groupID string) ([]string, error)
}

type ChatEphemeralConfigService struct {
	chatEphemeralConfigRepo ephemeralConfigStore
	groupOwners             groupOwnerChecker
	groupMembers            groupMemberLister
	// isTrustedService reports whether a caller is a trusted backend service (config.Env.IsTrustedServicePubkey);
	// nil trusts nobody
	isTrustedService func(pubkey string) bool
}

func NewChatEphemeralConfigService(
	ChatEphemeralConfigRepo *repo.ChatEphemeralConfigRepo,
	AdminKeyRepo *repo.AdminKeyRepo,
	GroupBotRepo *repo.GroupBotRepo,
	env config.Env,
) *ChatEphemeralConfigService {
	s := &ChatEphemeralConfigService{
		chatEphemeralConfigRepo: ChatEphemeralConfigRepo,
		groupOwners:             AdminKeyRepo,
		isTrustedService:        env.IsTrustedServicePubkey,
	}
	if GroupBotRepo != nil {
		s.groupMembers = GroupBotRepo
	}
	return s
}

// groupConfigFallbacks bounds the WARN lines of the mosavi-groups fallback (one per minute, the rest at DEBUG): while
// that database is unreachable every group read falls back.
var groupConfigFallbacks = log.NewLimiter(time.Minute)

// isHexPubkey is a 64-character hex string (either case)
func isHexPubkey(s string) bool {
	if len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// dmChatId is the chatId of a direct chat: the lowercase hex of the SHA-256 of the two public keys (lowercase hex) concatenated in ascending order.
// Consistent with the clients: Android Sha256Utils.digestPubkeys, RN packages/sdk/src/domain/dm-event.ts digestPubkeys.
// When a == b (a conversation with oneself) it is sha256(a+a), the same as the result of the client formula.
func dmChatId(a, b string) string {
	a, b = strings.ToLower(a), strings.ToLower(b)
	if a > b {
		a, b = b, a
	}
	sum := sha256.Sum256([]byte(a + b))
	return hex.EncodeToString(sum[:])
}

// authorizeSetConfig checks that the requester (the Pubkey header after the gateway verified the signature) may write the configuration of this conversation.
// For a direct chat every request must carry peerPubkey, and the chatId must be the one of caller + peer; the client version is never consulted.
func (s *ChatEphemeralConfigService) authorizeSetConfig(
	ctx *apicontext.ApiContext,
	caller string,
	req *req.EphemeralConfig,
) error {
	switch req.Type {
	case "dm":
		peer := strings.TrimSpace(req.PeerPubkey)
		if peer == "" {
			return xerror.WithCause(xerror.EphemeralPeerPubkeyRequired, fmt.Errorf("reject dm ephemeral config: peerPubkey is missing, caller=%s chatId=%s", logmask.Pubkey(caller), req.ChatId))
		}
		if !isHexPubkey(peer) {
			return xerror.WithCause(xerror.EphemeralPeerPubkeyRequired, fmt.Errorf("reject dm ephemeral config: invalid peerPubkey, caller=%s chatId=%s", logmask.Pubkey(caller), req.ChatId))
		}
		if !strings.EqualFold(dmChatId(caller, peer), strings.TrimSpace(req.ChatId)) {
			return xerror.WithCause(xerror.EphemeralChatForbidden, fmt.Errorf("reject dm ephemeral config: chatId does not match caller and peer, caller=%s peer=%s chatId=%s", logmask.Pubkey(caller), logmask.Pubkey(peer), req.ChatId))
		}
		return nil

	case "group":
		exists, err := s.chatEphemeralConfigRepo.GroupExistsInMosaviGroups(ctx, req.ChatId)
		if err != nil {
			return xerror.WithCause(xerror.InternalServerError, fmt.Errorf("failed to check group in mosavi-groups, groupId=%s: %w", req.ChatId, err))
		}
		if exists {
			return xerror.WithCause(xerror.EphemeralGroupManagedByGS, fmt.Errorf("reject group ephemeral config: group is managed by group service, caller=%s groupId=%s", logmask.Pubkey(caller), req.ChatId))
		}
		// For legacy groups only the owner may write: consistent with the current clients (Android ConversationProfileActivity.canBurnSetting,
		// iOS GroupChatDetailViewController+Action presentBurnAfterReadTTL both let only the owner through).
		// The owner check reuses AdminKeyRepo.IsGroupOwner (owner_pubkey of admin_keys with latest=true), the same definition as the leave-group check.
		if s.groupOwners == nil {
			return xerror.WithCause(xerror.InternalServerError, fmt.Errorf("group owner checker is not initialized"))
		}
		isOwner, err := s.groupOwners.IsGroupOwner(ctx, req.ChatId, caller)
		if err != nil {
			return xerror.WithCause(xerror.QueryAdminKeysFailure, fmt.Errorf("failed to check group owner, groupId=%s caller=%s: %w", req.ChatId, logmask.Pubkey(caller), err))
		}
		if !isOwner {
			return xerror.WithCause(xerror.EphemeralChatForbidden, fmt.Errorf("reject group ephemeral config: caller is not the group owner, caller=%s groupId=%s", logmask.Pubkey(caller), req.ChatId))
		}
		return nil
	}
	return fmt.Errorf("invalid chat type: %s", req.Type)
}

// SetChatEphemeralConfig sets the disappearing-message configuration
func (s *ChatEphemeralConfigService) SetChatEphemeralConfig(
	ctx *apicontext.ApiContext,
	req *req.EphemeralConfig,
) (*res.EphemeralConfig, error) {
	ctx.Trace()

	if req.Type != "group" && req.Type != "dm" {
		return nil, fmt.Errorf("invalid chat type: %s", req.Type)
	}

	if req.ChatId == "" {
		return nil, fmt.Errorf("chat key is required")
	}

	// Security: the requester must be a valid public key verified by the gateway and a participant of this conversation
	caller := strings.ToLower(strings.TrimSpace(ctx.Pubkey))
	if !isHexPubkey(caller) {
		return nil, xerror.WithCause(xerror.InvalidRequestHeaderError, fmt.Errorf("reject ephemeral config: missing or invalid Pubkey header, type=%s chatId=%s", req.Type, req.ChatId))
	}
	if err := s.authorizeSetConfig(ctx, caller, req); err != nil {
		return nil, err
	}

	var enabled bool
	if req.TTLSecs <= 0 {
		enabled = false
	} else {
		enabled = true
	}

	record, err := s.chatEphemeralConfigRepo.CreateOrUpdateConfig(
		ctx,
		req.Type,
		req.ChatId,
		enabled,
		req.TTLSecs,
	)

	if err != nil {
		return nil, fmt.Errorf("set ephemeral config, type=%s chatId=%s: %w", req.Type, req.ChatId, err) // logged by the controller
	}

	return record, nil
}

// authorizeReadConfig checks that the requester (the Pubkey header after the gateway verified the signature) may read
// the configuration of this conversation. A caller that is not a participant gets EphemeralConfigNotFound, the same
// answer as a conversation without a configuration, so the endpoint cannot be used to learn whether two other users
// have a direct chat with a timer, or what another group has set.
func (s *ChatEphemeralConfigService) authorizeReadConfig(
	ctx *apicontext.ApiContext,
	caller, chatType, chatId, peerPubkey string,
) error {
	switch chatType {
	case "dm":
		// The chatId of a direct chat is a hash of both public keys: the caller names the other participant, and the
		// chatId must be the one of caller + peer.
		peer := strings.TrimSpace(peerPubkey)
		if !isHexPubkey(peer) {
			return xerror.WithCause(xerror.EphemeralPeerPubkeyRequired, fmt.Errorf("reject dm ephemeral config read: peerPubkey is missing or invalid, caller=%s", logmask.Pubkey(caller)))
		}
		if !strings.EqualFold(dmChatId(caller, peer), strings.TrimSpace(chatId)) {
			return xerror.WithCause(xerror.EphemeralConfigNotFound, fmt.Errorf("reject dm ephemeral config read: chatId does not match caller and peer, caller=%s peer=%s", logmask.Pubkey(caller), logmask.Pubkey(peer)))
		}
		return nil

	case "group":
		if s.groupMembers == nil {
			return xerror.WithCause(xerror.InternalServerError, fmt.Errorf("group member lister is not initialized"))
		}
		members, err := s.groupMembers.QueryGroupMembersByGroupID(ctx, chatId)
		if err != nil {
			return xerror.WithCause(xerror.QueryGroupMembershipFailure, fmt.Errorf("failed to check group membership for ephemeral config read, groupId=%s caller=%s: %w", chatId, logmask.Pubkey(caller), err))
		}
		if !containsPubkey(members, caller) {
			return xerror.WithCause(xerror.EphemeralConfigNotFound, fmt.Errorf("reject group ephemeral config read: caller is not a member, caller=%s groupId=%s", logmask.Pubkey(caller), chatId))
		}
		return nil
	}
	return fmt.Errorf("invalid chat type: %s", chatType)
}

// GetChatEphemeralConfig queries the disappearing-message configuration of a conversation.
//
// The caller (ctx.Pubkey) must be a participant: for a direct chat peerPubkey names the other participant and chatId
// must be the direct-chat id of caller + peer; for a group the caller must be a current member. Trusted backend
// services (config.Env.IsTrustedServicePubkey, for example the call service) may read any conversation.
// "Not a participant" and "no configuration" both return EphemeralConfigNotFound.
func (s *ChatEphemeralConfigService) GetChatEphemeralConfig(
	ctx *apicontext.ApiContext,
	chatType string,
	chatId string,
	peerPubkey string,
) (*res.EphemeralConfig, error) {
	ctx.Trace()

	if chatType != "group" && chatType != "dm" {
		return nil, fmt.Errorf("invalid chat type: %s", chatType)
	}

	if chatId == "" {
		return nil, fmt.Errorf("chat key is required")
	}

	caller := strings.ToLower(strings.TrimSpace(ctx.Pubkey))
	if !isHexPubkey(caller) {
		return nil, xerror.WithCause(xerror.InvalidRequestHeaderError, fmt.Errorf("reject ephemeral config read: missing or invalid Pubkey header, type=%s", chatType))
	}
	if s.isTrustedService == nil || !s.isTrustedService(caller) {
		if err := s.authorizeReadConfig(ctx, caller, chatType, chatId, peerPubkey); err != nil {
			return nil, err
		}
	}

	if chatType == "group" {
		config, err := s.chatEphemeralConfigRepo.QueryGroupBurnAfterRead(ctx, chatId)
		if err == nil && config != nil {
			return config, nil
		}
		if err != nil {
			groupConfigFallbacks.Warnf(log.WithTraceIds(ctx.GetTraceId(), ctx.GetRootTraceId()),
				"failed to query mosavi-groups burnAfterRead, falling back to the chat config, groupId=%s: %s", chatId, log.SafeErr(err))
		}
	}

	config, err := s.chatEphemeralConfigRepo.QueryConfig(ctx, chatType, chatId)
	if ent.IsNotFound(err) {
		return nil, xerror.EphemeralConfigNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("query ephemeral config, type=%s chatId=%s: %w", chatType, chatId, err) // logged by the controller
	}

	return config, nil
}

// GetGroupConfigForGroupService is called internally by the group service and only queries the group configuration in the chat_ephemeral_configs table
func (s *ChatEphemeralConfigService) GetGroupConfigForGroupService(
	ctx *apicontext.ApiContext,
	chatId string,
) (*res.EphemeralConfig, error) {
	ctx.Trace()

	if chatId == "" {
		return nil, fmt.Errorf("chat key is required")
	}

	config, err := s.chatEphemeralConfigRepo.QueryConfig(ctx, "group", chatId)
	if err == nil {
		return config, nil
	}
	if ent.IsNotFound(err) {
		// When not configured it returns the disabled state, so that internal callers do not treat "not configured" as an error
		return &res.EphemeralConfig{
			Type:    "group",
			ChatId:  chatId,
			Enabled: false,
			TTLSecs: 0,
		}, nil
	}

	return nil, fmt.Errorf("query group ephemeral config, chatId=%s: %w", chatId, err) // logged by the controller
}
