package repo

import (
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// When Sql.RelayPath is not configured it falls back to relay (the same definition as the other relay queries in this repository).
func TestRegisteredPubkeyCondDefaultRelaySchema(t *testing.T) {
	want := "EXISTS (SELECT 1 FROM relay.event e WHERE e.pubkey = s.pubkey AND e.kind = 0)"
	assert.Equal(t, want, (&DailyUserMetricRepo{}).registeredPubkeyCond("s"))
	assert.Equal(t, want, NewDailyUserMetricRepo(nil, config.Env{}).registeredPubkeyCond("s"))
}

// The three kinds of queries (DAU / DAU regional split / WAU·MAU) all count only pubkeys that have a kind 0 in relay,
// and the relay schema comes from Sql.RelayPath; the record_date filter stays first.
func TestActiveUserQueriesRequireRegisteredPubkey(t *testing.T) {
	cases := []struct {
		name        string
		relayPath   string
		relaySchema string
	}{
		{name: "fallback", relayPath: "", relaySchema: "relay"},
		{name: "configured", relayPath: "other_relay", relaySchema: "other_relay"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var cfg config.Env
			cfg.Sql.RelayPath = tc.relayPath

			db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
			require.NoError(t, err)
			t.Cleanup(func() { db.Close() })
			repo := NewDailyUserMetricRepo(&infra.MossDBClient{RawDB: db}, cfg)
			ctx := apicontext.New()
			day := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)

			exists := regexp.QuoteMeta("EXISTS (SELECT 1 FROM " + tc.relaySchema + ".event e WHERE e.pubkey = s.pubkey AND e.kind = 0)")

			// All-platform DAU: record_date -> EXISTS
			mock.ExpectQuery(`WHERE s\.record_date IN \(\$1, \$2\) AND `+exists+`$`).
				WithArgs("2026-12-02", "2026-12-02 UTC+9").
				WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(10))
			n, err := repo.CountDAU(ctx, day)
			require.NoError(t, err)
			assert.Equal(t, 10, n)

			// Single-platform DAU: record_date -> os -> EXISTS
			mock.ExpectQuery(`WHERE s\.record_date IN \(\$1, \$2\) AND s\.os = \$3 AND `+exists+`$`).
				WithArgs("2026-12-02", "2026-12-02 UTC+9", "android").
				WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(4))
			n, err = repo.CountDAUAndroid(ctx, day)
			require.NoError(t, err)
			assert.Equal(t, 4, n)

			// Regional split
			mock.ExpectQuery(`WHERE s\.record_date IN \(\$1, \$2\)\s+AND ` + exists + `$`).
				WillReturnRows(sqlmock.NewRows([]string{"a", "b", "c", "d", "e"}).AddRow(1, 2, 3, 4, 5))
			rc, err := repo.CountDAURegionSplit(ctx, day)
			require.NoError(t, err)
			assert.Equal(t, DAURegionCounts{IOSDomestic: 1, IOSOverseas: 2, AndroidCNAPK: 3, AndroidGPCN: 4, AndroidOverseas: 5}, rc)

			// WAU / MAU (all platforms, single platform)
			mock.ExpectQuery(`WHERE s\.type = 'launch' AND s\.record_date IN \(\$1, \$2, \$3, \$4\) AND s\.os IN \('ios', 'android'\) AND ` + exists + `$`).
				WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(20))
			n, err = repo.CountActiveUsersByDateRange(ctx, "2026-12-01", "2026-12-02", "")
			require.NoError(t, err)
			assert.Equal(t, 20, n)

			mock.ExpectQuery(`WHERE s\.type = 'launch' AND s\.record_date IN \(\$1, \$2\) AND s\.os = \$3 AND `+exists+`$`).
				WithArgs("2026-12-02", "2026-12-02 UTC+9", "ios").
				WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(6))
			n, err = repo.CountActiveUsersByDateRange(ctx, "2026-12-02", "2026-12-02", "ios")
			require.NoError(t, err)
			assert.Equal(t, 6, n)

			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
