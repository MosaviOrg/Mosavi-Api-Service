package repo

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent/feedback"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/logmask"
)

// FeedbackRepo provides methods to interact with the GroupMembership data
type FeedbackRepo struct {
	db *infra.MossDBClient
}

// NewFeedbackRepo creates a new instance of FeedbackRepo
func NewFeedbackRepo(db *infra.MossDBClient) *FeedbackRepo {
	return &FeedbackRepo{db: db}
}

// Save retrieves all group IDs associated with a given member public key.
func (repo *FeedbackRepo) Save(
	ctx *apicontext.ApiContext,
	params req.PostFeedbackParams,
	extraString string,
	hexPubKey []byte,
	timestamp int64,
) (r *ent.Feedback, e error) {
	ctx.Trace()
	var extra map[string]interface{}

	err := json.Unmarshal([]byte(extraString), &extra)
	if err != nil {
		// The feedback is not stored and (nil, nil) is returned (existing behaviour, kept as is).
		log.WithTraceIds(ctx.GetTraceId(), ctx.GetRootTraceId()).
			Errorf("[FeedbackRepo][Save] feedback not stored: extra is not valid JSON (%d bytes): %v", len(extraString), err)
		return
	}

	// 2. Parse the base64 URL
	var decodedUrls []string
	for _, mediaUrl := range params.MediaUrls {
		decodedUrl, err := base64.StdEncoding.DecodeString(mediaUrl)
		if err != nil {
			log.WithTraceIds(ctx.GetTraceId(), ctx.GetRootTraceId()).Debugf("[FeedbackRepo][Save] media URL is not base64, skipped: %v", err)
			continue // if decoding fails, continue with the next URL
		}
		decodedUrls = append(decodedUrls, string(decodedUrl))
	}

	// 3. Parse log_url
	logUrl := make([]byte, 0)
	if params.LogUrl != "" {
		logUrl, err = base64.StdEncoding.DecodeString(params.LogUrl)
		if err != nil {
			log.WithTraceIds(ctx.GetTraceId(), ctx.GetRootTraceId()).Debugf("[FeedbackRepo][Save] log URL is not base64: %v", err)
		}
	}

	result, err := repo.db.Client.Feedback.
		Create().
		SetHexPubKey(hexPubKey).
		SetContent(params.Content).
		SetMediaUrls(decodedUrls).
		SetLogURL(string(logUrl)).
		SetExtra(extra).
		SetCreatedAt(timestamp).
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("[FEEDBACK_INSERT] insert failed, contentLen=%d, mediaUrlCount=%d, hasLogUrl=%t: %w",
			len(params.Content), len(decodedUrls), len(logUrl) > 0, err)
	}

	log.WithTraceIds(ctx.GetTraceId(), ctx.GetRootTraceId()).Debugf("[FEEDBACK_INSERT][SUCCESS] insert succeeded, ID=%d, hexPubKey=%s, contentLen=%d, mediaUrlCount=%d, hasLogUrl=%t, timestamp=%d",
		result.ID, logmask.Pubkey(hex.EncodeToString(hexPubKey)), len(params.Content), len(decodedUrls), len(logUrl) > 0, timestamp)

	return result, nil
}

// CheckSaveCountByPubkey retrieves all group IDs associated with a given member public key.
func (repo *FeedbackRepo) CheckSaveCountByPubkey(
	ctx *apicontext.ApiContext,
	hexPubKey []byte,
	from int64,
	to int64,
) (count int, e error) {
	ctx.Trace()

	query := repo.db.Client.Feedback.
		Query().
		Where(
			feedback.HexPubKeyEQ(hexPubKey),
		)

	if from != 0 {
		query = query.Where(feedback.CreatedAtGTE(from))
	}
	if to != 0 {
		query = query.Where(feedback.CreatedAtLTE(to))
	}
	// Query the feedback count
	count, err := query.Count(ctx)
	if err != nil {
		return 0, xerror.WithCause(xerror.FeedbackQueryFailure, err)
	}

	return count, e
}
