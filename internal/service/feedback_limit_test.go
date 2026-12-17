package service

import (
	"context"
	"testing"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent/enttest"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"
)

func newFeedbackSec10Service(t *testing.T, dsn string, limit int) (*FeedbackService, func() int64) {
	t.Helper()
	client := enttest.Open(t, "sqlite3", "file:"+dsn+"?mode=memory&cache=shared&_fk=1")
	t.Cleanup(func() { _ = client.Close() })
	env := config.Env{}
	env.Basic.FeedbackLimit = limit
	svc := NewFeedbackService(repo.NewFeedbackRepo(&infra.MossDBClient{Client: client}), env)
	onlyCreatedAt := func() int64 {
		row, err := client.Feedback.Query().Only(context.Background())
		require.NoError(t, err)
		return row.CreatedAt
	}
	return svc, onlyCreatedAt
}

const feedbackPubkey = "02ab"

func saveFeedback(svc *FeedbackService) error {
	return svc.Save(apicontext.New(), req.PostFeedbackParams{Content: "hello"}, "{}", feedbackPubkey)
}

// Security: the created_at of feedback is the moment the server receives the request, not the Timestamp of the client request header.
func TestFeedbackSaveUsesServerTime(t *testing.T) {
	svc, onlyCreatedAt := newFeedbackSec10Service(t, "fb_sec10_time", 10)
	serverNow := time.Date(2026, 11, 28, 12, 0, 0, 0, time.Local)
	svc.now = func() time.Time { return serverNow }

	require.NoError(t, saveFeedback(svc))
	require.Equal(t, serverNow.Unix(), onlyCreatedAt())
}

// Security: the daily limit counts by the "current day" of server time - feedback from the previous day does not take up the current day's quota, and once the current day is full, requests are rejected.
func TestFeedbackDailyLimitUsesServerDay(t *testing.T) {
	svc, _ := newFeedbackSec10Service(t, "fb_sec10_limit", 2)
	today := time.Date(2026, 11, 28, 12, 0, 0, 0, time.Local)
	yesterday := today.AddDate(0, 0, -1)

	svc.now = func() time.Time { return yesterday }
	require.NoError(t, saveFeedback(svc))
	require.NoError(t, saveFeedback(svc))
	require.ErrorIs(t, saveFeedback(svc), xerror.FeedbackIsLimited, "yesterday is full")

	svc.now = func() time.Time { return today }
	require.NoError(t, saveFeedback(svc), "yesterday's feedback must not count toward today")
	require.NoError(t, saveFeedback(svc))
	require.ErrorIs(t, saveFeedback(svc), xerror.FeedbackIsLimited, "today is full")
}
