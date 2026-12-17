package repo

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent/chatephemeralconfig"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	modelGorm "github.com/MosaviOrg/Mosavi-Api-Service/internal/model/gorm"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"gorm.io/gorm"
)

type ChatEphemeralConfigRepo struct {
	db          *infra.MossDBClient
	mossGroupDB *infra.MossGroupDBClient
}

func NewChatEphemeralConfigRepo(
	db *infra.MossDBClient,
	mossGroupDB *infra.MossGroupDBClient,
) *ChatEphemeralConfigRepo {
	return &ChatEphemeralConfigRepo{
		db:          db,
		mossGroupDB: mossGroupDB,
	}
}

// QueryConfig queries the disappearing-message configuration of a conversation
func (repo *ChatEphemeralConfigRepo) QueryConfig(
	ctx *apicontext.ApiContext,
	chatType string,
	chatId string,
) (*res.EphemeralConfig, error) {
	ctx.Trace()

	if repo.db == nil || repo.db.Client == nil {
		log.Debugf("db client not initialized")
		return nil, fmt.Errorf("database client is not initialized")
	}

	cfg, err := repo.db.Client.ChatEphemeralConfig.
		Query().
		Where(
			chatephemeralconfig.TypeEQ(chatType),
			chatephemeralconfig.ChatIDEQ(chatId),
		).
		Only(ctx)
	if err != nil {
		return nil, err
	}

	return &res.EphemeralConfig{
		Type:    cfg.Type,
		ChatId:  cfg.ChatID,
		Enabled: cfg.Enabled,
		TTLSecs: cfg.TTLSecs,
	}, nil
}

// CreateOrUpdateConfig creates or updates the disappearing-message configuration
func (repo *ChatEphemeralConfigRepo) CreateOrUpdateConfig(
	ctx *apicontext.ApiContext,
	chatType string,
	chatId string,
	enabled bool,
	ttlSecs int64,
) (*res.EphemeralConfig, error) {
	ctx.Trace()

	now := time.Now().UnixMilli()

	client := repo.db.Client.ChatEphemeralConfig

	// Check whether a record already exists
	existing, err := client.Query().
		Where(
			chatephemeralconfig.TypeEQ(chatType),
			chatephemeralconfig.ChatIDEQ(chatId),
		).
		Only(ctx)

	if ent.IsNotFound(err) {
		newConfig, createErr := client.Create().
			SetType(chatType).
			SetChatID(chatId).
			SetEnabled(enabled).
			SetTTLSecs(ttlSecs).
			SetCreatedAt(now).
			SetUpdatedAt(now).
			Save(ctx)

		if createErr != nil {
			return nil, createErr
		}
		return &res.EphemeralConfig{
			Type:    newConfig.Type,
			ChatId:  newConfig.ChatID,
			Enabled: newConfig.Enabled,
			TTLSecs: newConfig.TTLSecs,
		}, nil
	} else if err != nil {
		return nil, err
	}

	// Update the existing record
	updated, err := client.UpdateOne(existing).
		SetEnabled(enabled).
		SetTTLSecs(ttlSecs).
		SetUpdatedAt(now).
		Save(ctx)
	if err != nil {
		return nil, err
	}

	return &res.EphemeralConfig{
		Type:    updated.Type,
		ChatId:  updated.ChatID,
		Enabled: updated.Enabled,
		TTLSecs: updated.TTLSecs,
	}, err
}

// UpdateTTL updates only the TTL value
func (repo *ChatEphemeralConfigRepo) UpdateTTL(
	ctx *apicontext.ApiContext,
	chatType string,
	key string,
	ttlSecs int64,
) error {
	ctx.Trace()

	now := time.Now().UnixMilli()

	_, err := repo.db.Client.ChatEphemeralConfig.
		Update().
		Where(
			chatephemeralconfig.TypeEQ(chatType),
			chatephemeralconfig.ChatIDEQ(key),
		).
		SetTTLSecs(ttlSecs).
		SetUpdatedAt(now).
		Save(ctx)
	return err
}

type burnAfterReadPayload struct {
	Type int   `json:"type"`
	TTL  int64 `json:"ttl"`
}

// QueryGroupBurnAfterRead queries the group burn_after_read configuration (from mosavi-groups)
func (repo *ChatEphemeralConfigRepo) QueryGroupBurnAfterRead(
	ctx *apicontext.ApiContext,
	groupID string,
) (*res.EphemeralConfig, error) {
	ctx.Trace()

	if repo.mossGroupDB == nil || repo.mossGroupDB.DB == nil {
		return nil, fmt.Errorf("mosavi group db client is not initialized")
	}

	var group modelGorm.Group
	if err := repo.mossGroupDB.DB.WithContext(ctx).
		Where("group_id = ?", groupID).
		First(&group).Error; err != nil {
		return nil, err
	}

	var metadata modelGorm.GroupMetadataHistory
	if err := repo.mossGroupDB.DB.WithContext(ctx).
		Where("group_id = ? AND ver = ?", groupID, group.MetadataVer).
		First(&metadata).Error; err != nil {
		return nil, err
	}

	payload := burnAfterReadPayload{}
	if len(metadata.BurnAfterRead) > 0 {
		if err := json.Unmarshal(metadata.BurnAfterRead, &payload); err != nil {
			return nil, err
		}
	}

	enabled := payload.Type != 0 && payload.TTL > 0
	ttlSecs := int64(0)
	if enabled {
		ttlSecs = payload.TTL
	}

	return &res.EphemeralConfig{
		Type:    "group",
		ChatId:  groupID,
		Enabled: enabled,
		TTLSecs: ttlSecs,
	}, nil
}

// GroupExistsInMosaviGroups checks whether the group is already in mosavi-groups.
// For an existing group, mosavi-groups is authoritative for its disappearing-message configuration, and this service's chat_ephemeral_configs is no longer written.
// When the mosavi-groups client is not initialized it returns an error (the write is rejected on failure, not let through as a legacy group).
func (repo *ChatEphemeralConfigRepo) GroupExistsInMosaviGroups(
	ctx *apicontext.ApiContext,
	groupID string,
) (bool, error) {
	ctx.Trace()

	if repo.mossGroupDB == nil || repo.mossGroupDB.DB == nil {
		return false, fmt.Errorf("mosavi group db client is not initialized")
	}

	var group modelGorm.Group
	err := repo.mossGroupDB.DB.WithContext(ctx).
		Select("id").
		Where("group_id = ?", groupID).
		First(&group).Error
	if err == nil {
		return true, nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	return false, err
}
