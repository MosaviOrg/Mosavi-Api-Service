package repo

import (
	"fmt"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent/adminkey"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
)

type AdminKeyRepo struct {
	db *infra.MossDBClient
}

func NewAdminKeyRepo(db *infra.MossDBClient) *AdminKeyRepo {
	return &AdminKeyRepo{
		db: db,
	}
}

func (repo *AdminKeyRepo) QueryAdminKeys(
	ctx *apicontext.ApiContext,
	groupID, adminPubkey string,
) ([]res.AdminKeyInfo, error) {
	ctx.Trace()

	if repo.db == nil || repo.db.Client == nil {
		return nil, fmt.Errorf("database client is not initialized")
	}

	adminKeys, err := repo.db.Client.AdminKey.
		Query().
		Where(
			adminkey.GroupIDEQ(groupID),
			adminkey.UserPubkeyEQ(adminPubkey),
		).
		Order(ent.Desc(adminkey.FieldCreatedAt)).
		All(ctx)
	if err != nil {
		return nil, fmt.Errorf("query admin keys, groupID=%s: %w", groupID, err)
	}

	var adminKeyInfos []res.AdminKeyInfo
	for _, key := range adminKeys {
		adminKeyInfos = append(adminKeyInfos, res.AdminKeyInfo{
			EncryptPubkey: key.OwnerPubkey,
			EncryptedKey:  key.EncryptedPrivateKey,
			CreatedAt:     key.CreatedAt.Unix(),
		})

	}
	return adminKeyInfos, nil
}

func (repo *AdminKeyRepo) IsGroupOwner(
	ctx *apicontext.ApiContext,
	groupID, pubkey string,
) (bool, error) {
	ctx.Trace()

	if repo.db == nil || repo.db.Client == nil {
		return false, fmt.Errorf("database client is not initialized")
	}

	ownerPubkeys, err := repo.db.Client.AdminKey.
		Query().
		Where(
			adminkey.GroupIDEQ(groupID),
			adminkey.LatestEQ(true),
		).
		Select(adminkey.FieldOwnerPubkey).
		Strings(ctx)
	if err != nil {
		return false, err
	}
	if len(ownerPubkeys) == 0 {
		// No owner yet
		return false, nil
	}
	ownerPubkey := ownerPubkeys[0] // Should be only one owner per group
	return ownerPubkey == pubkey, nil

}
