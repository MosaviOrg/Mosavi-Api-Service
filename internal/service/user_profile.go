package service

import (
	"encoding/json"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
)

// User profile Redis cache. Currently only the backfill warm-up writes to it; the read API is not implemented yet.
// key=user_profile:{pubkey}, value=business fields JSON, TTL tentatively 1 week.

const userProfileCacheTTL = 7 * 24 * time.Hour

func userProfileCacheKey(pubkey string) string {
	return "user_profile:" + pubkey
}

// setUserProfileCacheBatch writes the cache in batch through a pipeline (used by the backfill warm-up).
func setUserProfileCacheBatch(r *infra.Redis, dtos []*res.GetUserProfileResponse) error {
	if len(dtos) == 0 {
		return nil
	}
	pipe := r.Client.Pipeline()
	for _, d := range dtos {
		raw, err := json.Marshal(d)
		if err != nil {
			continue
		}
		pipe.Set(userProfileCacheKey(d.Pubkey), raw, userProfileCacheTTL)
	}
	_, err := pipe.Exec()
	return err
}
