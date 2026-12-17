package service

import (
	"encoding/hex"
	"errors"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/logmask"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/slack"
)

// FeedbackService provides methods to get user group IDs
type FeedbackService struct {
	feedbackRepo *repo.FeedbackRepo
	env          config.Env
	// now is the source of the feedback time and of the day used for the daily limit: the moment the server receives the request. Replaceable in tests.
	now func() time.Time
}

// NewFeedbackService creates a new instance of FeedbackService
func NewFeedbackService(repo *repo.FeedbackRepo, env config.Env) *FeedbackService {
	return &FeedbackService{
		feedbackRepo: repo,
		env:          env,
		now:          time.Now,
	}
}

// Save to repo
func (s *FeedbackService) Save(
	ctx *apicontext.ApiContext,
	params req.PostFeedbackParams,
	extraString string,
	pubkey string,
) error {
	ctx.Trace()

	// 1. Convert pubkey
	hexPubKey, err := hex.DecodeString(pubkey)
	if err != nil {
		log.WithTraceIds(ctx.GetTraceId(), ctx.GetRootTraceId()).Debugf("[FeedbackService][Save] pubkey header is not hex, stored empty, pubkey=%s: %v", logmask.Pubkey(pubkey), err)
		hexPubKey = make([]byte, 0)
	}

	// 2. Handle from / to
	// The feedback time and the "current day" of the daily limit are always the moment the server receives the request. It used to take the Timestamp request header (the client clock):
	//   the stored time could be rewritten, and the day range was computed from the date the client gave, so changing the date bypassed the daily limit.
	currentTimestamp := s.now().Unix()

	// Convert the timestamp to the time.Time type
	currentTime := time.Unix(currentTimestamp, 0)

	// Get the time zone of the current time
	loc := currentTime.Location()

	// Get the midnight time of the current day
	startOfDay := time.Date(
		currentTime.Year(), currentTime.Month(), currentTime.Day(),
		0, 0, 0, 0, loc,
	)

	// Get the midnight time of the next day (i.e. the end time of the current day)
	endOfDay := startOfDay.AddDate(0, 0, 1)

	// Convert the time back to a Unix timestamp (seconds)
	from := startOfDay.Unix()
	to := endOfDay.Unix()

	// 3. Check whether the limit has been reached
	count, err := s.feedbackRepo.CheckSaveCountByPubkey(ctx, hexPubKey, from, to)
	if err != nil {
		return err // FeedbackQueryFailure with the cause, logged by the controller
	}
	if count >= s.env.Basic.FeedbackLimit {
		return xerror.FeedbackIsLimited
	}

	// 4. Insert the data
	result, err := s.feedbackRepo.Save(ctx, params, extraString, hexPubKey, currentTimestamp)
	if err != nil {
		return xerror.WithCause(xerror.FeedbackSaveFailure, err)
	}

	// 5. Report to Slack [START]
	if err := slack.Report(
		result,
		s.env); err != nil {
		// best effort: the feedback is saved; no webhook configured is a normal setup
		if errors.Is(err, xerror.SlackNotFoundChannel) {
			log.WithTraceIds(ctx.GetTraceId(), ctx.GetRootTraceId()).Debug("[FeedbackService][Save] Slack feedback webhook not configured, notification skipped")
		} else {
			log.WithTraceIds(ctx.GetTraceId(), ctx.GetRootTraceId()).Warnf("[FeedbackService][Save] Slack notification failed (feedback saved): %s", log.SafeErr(err))
		}
	}

	return nil
}
