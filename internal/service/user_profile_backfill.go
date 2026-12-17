package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	resmodel "github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/alphabetic"
)

// UserProfileBackfillService implements the one-off historical backfill:
// pages through relay.event(kind=0) in ascending (created_at, id) order, parses content,
// upserts into mosavi_user.user_profile, and writes the checkpoint to profile_migration_state.
type UserProfileBackfillService struct {
	repo  *repo.UserProfileBackfillRepo
	redis *infra.Redis // Redis warmed up by the backfill
}

func NewUserProfileBackfillService(r *repo.UserProfileBackfillRepo, redisClient *infra.Redis) *UserProfileBackfillService {
	return &UserProfileBackfillService{repo: r, redis: redisClient}
}

// backfillRowToDTO converts a backfill row to the cache / response DTO (a subset of the business fields).
func backfillRowToDTO(row repo.ProfileRow) *resmodel.GetUserProfileResponse {
	return &resmodel.GetUserProfileResponse{
		Pubkey:    row.Pubkey,
		Name:      row.Name,
		Avatar:    row.Avatar,
		About:     row.About,
		Nip05:     row.Nip05,
		Lud16:     row.Lud16,
		Gender:    row.Gender,
		Location:  row.Location,
		Deleted:   row.Deleted,
		CreatedAt: row.CreatedAt,
	}
}

// BackfillResult is the backfill result statistics.
type BackfillResult struct {
	Scanned  int64 // number of rows scanned this time
	Upserted int64 // number of rows actually written / updated
	BadParse int64 // number of rows whose content failed to parse (still stored with parse_ok=false)
	Duration time.Duration
}

// profileMetadata is the minimal set of parsed fields of kind=0 content (v1).
type profileMetadata struct {
	Name     string
	Picture  string
	About    string
	Nip05    string
	Lud16    string
	Gender   string
	Location string
	Deleted  *bool
}

// parseProfileContent parses the content JSON tolerantly. On failure it returns ok=false (not discarded; the caller stores it with parse_ok=false).
func parseProfileContent(content string) (profileMetadata, bool) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(content), &raw); err != nil {
		return profileMetadata{}, false
	}
	return profileMetadata{
		Name:     jsonString(raw, "name"),
		Picture:  jsonString(raw, "picture"),
		About:    jsonString(raw, "about"),
		Nip05:    jsonString(raw, "nip05"),
		Lud16:    jsonString(raw, "lud16"),
		Gender:   jsonString(raw, "gender"),
		Location: jsonString(raw, "location"),
		Deleted:  jsonBoolPtr(raw, "deleted"),
	}, true
}

// jsonString gets a string field; a non-string / missing field returns "".
func jsonString(raw map[string]json.RawMessage, key string) string {
	v, ok := raw[key]
	if !ok {
		return ""
	}
	var s string
	if json.Unmarshal(v, &s) == nil {
		return s
	}
	return ""
}

// jsonBoolPtr gets a boolean field; a non-boolean / missing field returns nil.
func jsonBoolPtr(raw map[string]json.RawMessage, key string) *bool {
	v, ok := raw[key]
	if !ok {
		return nil
	}
	var b bool
	if json.Unmarshal(v, &b) == nil {
		return &b
	}
	return nil
}

// Run executes the backfill. dryRun only counts and does not write; reset clears the checkpoint and starts over.
func (s *UserProfileBackfillService) Run(ctx context.Context, batchSize int, dryRun, reset bool) (*BackfillResult, error) {
	start := time.Now()
	if batchSize <= 0 {
		batchSize = 500
	}
	res := &BackfillResult{}

	// dry-run scans everything from the beginning to verify counts / parsing, and does not read / write the DB checkpoint;
	// a real run uses the persistent checkpoint (reset decides whether to clear it first).
	var lastCreatedAt int64
	var lastEventID string
	var processed int64
	if dryRun {
		log.Infof("[user_profile_backfill] dry-run: scanning from the beginning (ignoring the DB checkpoint)")
	} else {
		if reset {
			if err := s.repo.ResetCursor(ctx); err != nil {
				return nil, fmt.Errorf("reset cursor: %w", err)
			}
			log.Infof("[user_profile_backfill] cursor reset")
		}
		var err error
		lastCreatedAt, lastEventID, processed, err = s.repo.LoadCursor(ctx)
		if err != nil {
			return nil, fmt.Errorf("load cursor: %w", err)
		}
		if lastCreatedAt > 0 || lastEventID != "" {
			log.Infof("[user_profile_backfill] resume from cursor created_at=%d id=%s processed=%d", lastCreatedAt, lastEventID, processed)
		}
	}

	for {
		rows, err := s.repo.FetchKind0Batch(ctx, lastCreatedAt, lastEventID, batchSize)
		if err != nil {
			return nil, fmt.Errorf("fetch batch: %w", err)
		}
		if len(rows) == 0 {
			break
		}

		now := time.Now().Unix()
		profileRows := make([]repo.ProfileRow, 0, len(rows))
		for _, row := range rows {
			meta, parseOK := parseProfileContent(row.Content)
			if !parseOK {
				res.BadParse++
			}
			// precompute the AlphabeticIndex keys together with name (the same engine as the channel side),
			// backfill is the main entry of the relay -> user_profile incremental sync, and romaji is stored with each of its cron rounds.
			nameRomaji, nameGroup := alphabetic.Convert(meta.Name)
			profileRows = append(profileRows, repo.ProfileRow{
				Pubkey:     row.Pubkey,
				Name:       meta.Name,
				NameRomaji: nameRomaji,
				NameGroup:  nameGroup,
				Avatar:     meta.Picture,
				About:      meta.About,
				Nip05:      meta.Nip05,
				Lud16:      meta.Lud16,
				Gender:     meta.Gender,
				Location:   meta.Location,
				Deleted:    meta.Deleted,
				CreatedAt:  row.CreatedAt,
				RawContent: row.Content,
				ParseOK:    parseOK,
				InsertedAt: now,
			})
			// Advance the in-memory cursor (dry-run also pages to the next batch based on it)
			lastCreatedAt = row.CreatedAt
			lastEventID = row.ID
		}
		res.Scanned += int64(len(rows))

		if dryRun {
			log.Infof("[user_profile_backfill] dry-run scanned=%d badParse=%d cursor=(%d,%s)", res.Scanned, res.BadParse, lastCreatedAt, lastEventID)
			continue
		}

		n, err := s.repo.BatchUpsert(ctx, profileRows)
		if err != nil {
			return nil, fmt.Errorf("batch upsert: %w", err)
		}
		res.Upserted += n
		processed += int64(len(rows))
		// Write the DB first, then save the cursor: if it crashes between the two steps, a restart pulls this batch again and upserts again,
		// relying on ON CONFLICT idempotency as a safety net (no data loss); processed_count may be slightly too large.
		if err := s.repo.SaveCursor(ctx, lastCreatedAt, lastEventID, processed); err != nil {
			return nil, fmt.Errorf("save cursor: %w", err)
		}

		// Warm up Redis (on failure only log, without interrupting the backfill)
		dtos := make([]*resmodel.GetUserProfileResponse, 0, len(profileRows))
		for i := range profileRows {
			dtos = append(dtos, backfillRowToDTO(profileRows[i]))
		}
		if err := setUserProfileCacheBatch(s.redis, dtos); err != nil {
			log.Warnf("[user_profile_backfill] cache prewarm err: %s", log.SafeErr(err))
		}

		log.Infof("[user_profile_backfill] progress scanned=%d upserted=%d badParse=%d cursor=(%d,%s)", res.Scanned, res.Upserted, res.BadParse, lastCreatedAt, lastEventID)
	}

	res.Duration = time.Since(start)
	return res, nil
}
