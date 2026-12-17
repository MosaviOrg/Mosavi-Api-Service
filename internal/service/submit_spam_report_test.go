package service

import (
	"context"
	"testing"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent/enttest"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"
)

// Security: the report time (created_at) is the moment the server receives the request, not the Timestamp of the client request header.
func TestSubmitSpamReportSaveUsesServerTime(t *testing.T) {
	client := enttest.Open(t, "sqlite3", "file:submit_spam_report?mode=memory&cache=shared&_fk=1")
	t.Cleanup(func() { _ = client.Close() })

	serverNow := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	svc := NewSubmitSpamReportService(repo.NewSubmitSpamReportRepo(&infra.MossDBClient{Client: client}))
	svc.now = func() time.Time { return serverNow }

	params := req.PostSubmitSpamReportParams{Type: "moment", ReportID: "post-1"}
	require.NoError(t, svc.Save(apicontext.New(), params, "02ab"))

	rows, err := client.SubmitSpamReport.Query().All(context.Background())
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, serverNow.Unix(), rows[0].CreatedAt)
	require.Equal(t, "moment", rows[0].Type)
	require.Equal(t, "post-1", rows[0].ReportID)
}

// The default clock is time.Now: when not injected, the stored time falls between before and after the call.
func TestSubmitSpamReportDefaultClock(t *testing.T) {
	client := enttest.Open(t, "sqlite3", "file:sec10b?mode=memory&cache=shared&_fk=1")
	t.Cleanup(func() { _ = client.Close() })

	svc := NewSubmitSpamReportService(repo.NewSubmitSpamReportRepo(&infra.MossDBClient{Client: client}))
	before := time.Now().Unix()
	require.NoError(t, svc.Save(apicontext.New(), req.PostSubmitSpamReportParams{Type: "channel", ReportID: "c1"}, "02ab"))
	after := time.Now().Unix()

	row, err := client.SubmitSpamReport.Query().Only(context.Background())
	require.NoError(t, err)
	require.GreaterOrEqual(t, row.CreatedAt, before)
	require.LessOrEqual(t, row.CreatedAt, after)
}
