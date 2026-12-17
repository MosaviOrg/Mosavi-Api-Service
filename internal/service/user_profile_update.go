package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/logmask"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/alphabetic"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/nostr_ext"
	"github.com/nbd-wtf/go-nostr"
)

// UserProfileService implements the user profile write endpoints (shared controller/service/repo):
//   - updateMyProfile (PUT)
//   - createMyProfile (POST, existence check before creation)
//
// After saving the supported metadata fields (dynamic column-set upsert), the original metadata is published to the Relay.
type UserProfileService struct {
	repo   *repo.UserProfileRepo
	config config.Env
	redis  *infra.Redis
}

func NewUserProfileService(r *repo.UserProfileRepo, cfg config.Env, redis *infra.Redis) *UserProfileService {
	return &UserProfileService{repo: r, config: cfg, redis: redis}
}

// updateProfileContent is the presence-aware parse result of content.
// Optional fields are pointers: nil means the field did not appear in content (skipped on upsert, keeping the original value).
type updateProfileContent struct {
	Name     string // required
	Avatar   *string
	About    *string
	Nip05    *string
	Lud16    *string
	Gender   *string
	Location *string
	Deleted  *bool
}

// validateMeta is the shared validation stage (same for Create/Update):
// kind=0 + content parsing + name required (4602) -> pubkey matches + signature (6602).
// Returns the parsed content and the constructed nostr event (reused by upsert and publish).
func (s *UserProfileService) validateMeta(ctx *apicontext.ApiContext, meta req.NostrEvent, callerPubkey string) (*updateProfileContent, *nostr.Event, error) {
	logger := log.WithTraceIds(ctx.GetTraceId(), ctx.GetRootTraceId())

	if meta.Kind != 0 {
		logger.Debugf("[USER_PROFILE][INVALID_KIND] kind=%d", meta.Kind)
		return nil, nil, xerror.RequestParamsValidateError
	}
	parsed, err := parseUpdateProfileContent(meta.Content)
	if err != nil {
		logger.Debugf("[USER_PROFILE][INVALID_CONTENT] err=%v", err)
		return nil, nil, xerror.RequestParamsValidateError
	}
	// pubkey mismatch / bad signature: UserProfilePubkeyMismatch is rated by the controller (rate-limited WARN)
	if meta.Pubkey != callerPubkey {
		return nil, nil, xerror.WithCause(xerror.UserProfilePubkeyMismatch, fmt.Errorf("[USER_PROFILE][PUBKEY_MISMATCH] event=%s caller=%s",
			logmask.Pubkey(meta.Pubkey), logmask.Pubkey(callerPubkey)))
	}
	event := nostr_ext.BuildEvent(meta)
	if ok, sigErr := event.CheckSignature(); sigErr != nil || !ok {
		return nil, nil, xerror.WithCause(xerror.UserProfilePubkeyMismatch, fmt.Errorf("[USER_PROFILE][SIG_INVALID] event=%s: %v", event.ID, sigErr))
	}
	return parsed, event, nil
}

// upsertAndPublish is the shared execution stage (same for Create/Update):
// dynamic column-set upsert (6603) -> Relay publish with >=1 success (6604) -> cache invalidation (best-effort).
func (s *UserProfileService) upsertAndPublish(ctx *apicontext.ApiContext, meta req.NostrEvent, parsed *updateProfileContent, event *nostr.Event) error {
	logger := log.WithTraceIds(ctx.GetTraceId(), ctx.GetRootTraceId())

	// compute the AlphabeticIndex precomputed keys on write (the same engine as alphabetic.Convert on the channel side).
	nameRomaji, nameGroup := alphabetic.Convert(parsed.Name)
	row := repo.ProfileUpsert{
		Pubkey:     meta.Pubkey,
		Name:       parsed.Name,
		NameRomaji: nameRomaji,
		NameGroup:  nameGroup,
		Avatar:     parsed.Avatar,
		About:      parsed.About,
		Nip05:      parsed.Nip05,
		Lud16:      parsed.Lud16,
		Gender:     parsed.Gender,
		Location:   parsed.Location,
		Deleted:    parsed.Deleted,
		CreatedAt:  meta.CreatedAt,
		RawContent: meta.Content,
		ParseOK:    true,
		InsertedAt: time.Now().Unix(),
	}
	if err := s.repo.UpsertProfile(ctx, row); err != nil {
		return xerror.WithCause(xerror.UserProfileUpsertFailure, fmt.Errorf("[USER_PROFILE][UPSERT_FAILURE]: %w", err))
	}

	// The error of SendEventToRelays is always nil; failure information is in the per-relay results
	results, _ := nostr_ext.SendEventToRelays(ctx, s.config, []nostr.Event{*event})
	anySuccess := false
	for _, r := range results {
		if r.Success {
			anySuccess = true
			break
		}
	}
	if !anySuccess {
		return xerror.WithCause(xerror.UserProfileRelayPublishFailure,
			fmt.Errorf("[USER_PROFILE][RELAY_PUBLISH_FAILURE] event=%s failed on all %d relays, first error: %w", event.ID, len(results), firstRelayError(results)))
	}

	s.invalidateProfileCache(logger, meta.Pubkey)
	logger.Infof("[USER_PROFILE][SUCCESS] profile published, pubkey=%s relays=%d", logmask.Pubkey(meta.Pubkey), len(results))
	return nil
}

// UpdateMyProfile updates the user profile (PUT /api/v1/me/profile): validate -> upsert -> publish. No existence check (upsert naturally inserts / updates).
func (s *UserProfileService) UpdateMyProfile(ctx *apicontext.ApiContext, params req.UpdateMyProfileParams, callerPubkey string) error {
	parsed, event, err := s.validateMeta(ctx, params.Metadata, callerPubkey)
	if err != nil {
		return err
	}
	return s.upsertAndPublish(ctx, params.Metadata, parsed, event)
}

// parseUpdateProfileContent parses the content JSON in a presence-aware way.
// name missing / empty -> returns an error (4602); an optional field that does not appear -> a nil pointer (skipped by upsert).
func parseUpdateProfileContent(content string) (*updateProfileContent, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(content), &raw); err != nil {
		return nil, err
	}
	name := optString(raw, "name")
	if name == nil || *name == "" {
		return nil, fmt.Errorf("content.name is required")
	}
	return &updateProfileContent{
		Name:     *name,
		Avatar:   optString(raw, "picture"), // content.picture → avatar
		About:    optString(raw, "about"),
		Nip05:    optString(raw, "nip05"),
		Lud16:    optString(raw, "lud16"),
		Gender:   optString(raw, "gender"),
		Location: optString(raw, "location"),
		Deleted:  jsonBoolPtr(raw, "deleted"), // reuses the helper of user_profile_backfill
	}, nil
}

// optString gets a string field: key missing or value not a string -> returns nil (treated as not appearing, skipped by upsert,
// so that a wrongly typed value does not overwrite the original column); appears and is a valid string (an empty string "" means explicit clear) -> returns that value.
func optString(raw map[string]json.RawMessage, key string) *string {
	v, ok := raw[key]
	if !ok {
		return nil
	}
	var s string
	if err := json.Unmarshal(v, &s); err != nil {
		return nil
	}
	return &s
}

// invalidateProfileCache invalidates the user profile cache on a best-effort basis.
func (s *UserProfileService) invalidateProfileCache(logger *log.ContextLogger, pubkey string) {
	if s.redis == nil {
		return
	}
	if err := s.redis.Client.Del(userProfileCacheKey(pubkey)).Err(); err != nil {
		logger.Warnf("[USER_PROFILE] cache invalidate failed, pubkey=%s: %s", logmask.Pubkey(pubkey), log.SafeErr(err))
	}
}

// firstRelayError returns the first per-relay error of a publish, or an error saying that no relay was tried.
func firstRelayError(results []nostr_ext.RelaySendResult) error {
	for _, r := range results {
		if r.Error != nil {
			return r.Error
		}
	}
	return errors.New("no relay result")
}
