package repo

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent/dailyusermetric"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent/userfirstseen"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
)

// DailyUserMetricRepo handles persistence for daily user metrics.
type DailyUserMetricRepo struct {
	db *infra.MossDBClient

	userFirstSeenTable string
	gatewaySchema      string      // schema of the gateway statistics table, see gatewayStatsTable() for the value
	schemas            chatSchemas // schema of the relay event table (Sql.RelayPath)
	createdAtIsUnixOK  *bool
	createdAtTypeLock  sync.Mutex
}

func NewDailyUserMetricRepo(db *infra.MossDBClient, config config.Env) *DailyUserMetricRepo {
	schema := config.Sql.Path
	if schema == "" {
		schema = "moss_api"
	}
	return &DailyUserMetricRepo{
		db:                 db,
		userFirstSeenTable: fmt.Sprintf("%s.%s", schema, "user_first_seens"),
		gatewaySchema:      config.Sql.GatewayPath,
		schemas:            newChatSchemas(config),
	}
}

// defaultGatewaySchema is the hard-coded value from before the change; when Sql.GatewayPath is not configured, behaviour is the same as before.
const defaultGatewaySchema = "gateway"

// gatewayStatsTable returns the gateway statistics table name with its schema.
// The fallback lives on the read side rather than in the constructor: for a zero-value repo the generated SQL is the same as before the change.
func (repo *DailyUserMetricRepo) gatewayStatsTable() string {
	schema := repo.gatewaySchema
	if schema == "" {
		schema = defaultGatewaySchema
	}
	return schema + ".user_daily_identity_first_stats"
}

// registeredPubkeyCond returns the "registered" condition: the pubkey has at least one kind 0 (profile) event in the relay event table.
//
// The gateway writes the Pubkey from the request header into the statistics table before verifying the signature, so inflating with random Pubkeys would all count toward the active numbers;
// the active numbers (DAU / WAU / MAU) count only registered pubkeys (decided by the owner, 2026-12-03).
// alias is the alias of the outer statistics table; EXISTS looks up relay.event by pubkey equality (pubkeyprefix index),
// placed after the record_date filter so it only applies to the rows left after the index narrows the range.
func (repo *DailyUserMetricRepo) registeredPubkeyCond(alias string) string {
	return fmt.Sprintf("EXISTS (SELECT 1 FROM %s.event e WHERE e.pubkey = %s.pubkey AND e.kind = 0)",
		repo.schemas.relaySchema(), alias)
}

func (repo *DailyUserMetricRepo) GetMetricByDay(ctx *apicontext.ApiContext, day time.Time) (*ent.DailyUserMetric, error) {
	ctx.Trace()

	if repo.db == nil || repo.db.Client == nil {
		return nil, fmt.Errorf("database client is not initialized")
	}

	metric, err := repo.db.Client.DailyUserMetric.
		Query().
		Where(dailyusermetric.DayEQ(day)).
		Only(ctx)
	if err != nil {
		return nil, err
	}

	return metric, nil
}

// DailyUserMetricUpsertInput holds all fields for upserting a daily user metric.
type DailyUserMetricUpsertInput struct {
	Day                             time.Time
	TotalUsers                      int
	NewUsers                        int
	DauUsers                        int
	TotalUsersIOS                   int
	NewUsersIOS                     int
	DauUsersIOS                     int
	TotalUsersAndroid               int
	NewUsersAndroid                 int
	DauUsersAndroid                 int
	CountlyNewUsersIOSBefore1_8     int
	CountlyNewUsersAndroidBefore1_8 int
	CountlyNewUsersIOSSince1_8      int
	CountlyNewUsersAndroidSince1_8  int
	PosthogNewUsersIOS              int
	PosthogNewUsersAndroid          int
	PosthogNewUsersAndroidOverseas  int
	PosthogNewUsersAndroidDomestic  int
	PosthogNewUsersIOSDomestic      int
	PosthogNewUsersIOSOverseas      int
	DauDomestic                     int
	DauOverseas                     int
	DauIOSDomestic                  int
	DauIOSOverseas                  int
	DauAndroidDomestic              int
	DauAndroidOverseas              int
	DauAndroidCNAPK                 int
	DauAndroidGPCN                  int
}

func (repo *DailyUserMetricRepo) UpsertMetric(
	ctx *apicontext.ApiContext,
	input DailyUserMetricUpsertInput,
) (*ent.DailyUserMetric, error) {
	ctx.Trace()

	if repo.db == nil || repo.db.Client == nil {
		return nil, fmt.Errorf("database client is not initialized")
	}

	id, err := repo.db.Client.DailyUserMetric.
		Create().
		SetDay(input.Day).
		SetTotalUsersApp(input.TotalUsers).
		SetNewUsersApp(input.NewUsers).
		SetDauApp(input.DauUsers).
		SetTotalUsersIos(input.TotalUsersIOS).
		SetNewUsersIos(input.NewUsersIOS).
		SetDauIos(input.DauUsersIOS).
		SetTotalUsersAndroid(input.TotalUsersAndroid).
		SetNewUsersAndroid(input.NewUsersAndroid).
		SetDauAndroid(input.DauUsersAndroid).
		SetCountlyNewUsersIosBefore18(input.CountlyNewUsersIOSBefore1_8).
		SetCountlyNewUsersAndroidBefore18(input.CountlyNewUsersAndroidBefore1_8).
		SetCountlyNewUsersIosSince18(input.CountlyNewUsersIOSSince1_8).
		SetCountlyNewUsersAndroidSince18(input.CountlyNewUsersAndroidSince1_8).
		SetPosthogNewUsersIos(input.PosthogNewUsersIOS).
		SetPosthogNewUsersAndroid(input.PosthogNewUsersAndroid).
		SetPosthogNewUsersAndroidOverseas(input.PosthogNewUsersAndroidOverseas).
		SetPosthogNewUsersAndroidDomestic(input.PosthogNewUsersAndroidDomestic).
		SetPosthogNewUsersIosDomestic(input.PosthogNewUsersIOSDomestic).
		SetPosthogNewUsersIosOverseas(input.PosthogNewUsersIOSOverseas).
		SetDauDomestic(input.DauDomestic).
		SetDauOverseas(input.DauOverseas).
		SetDauIosDomestic(input.DauIOSDomestic).
		SetDauIosOverseas(input.DauIOSOverseas).
		SetDauAndroidDomestic(input.DauAndroidDomestic).
		SetDauAndroidOverseas(input.DauAndroidOverseas).
		SetDauAndroidCnApk(input.DauAndroidCNAPK).
		SetDauAndroidGpCn(input.DauAndroidGPCN).
		OnConflictColumns(dailyusermetric.FieldDay).
		UpdateNewValues().
		ID(ctx)
	if err != nil {
		log.Debugf("[DailyUserMetricRepo] failed to upsert metric: %v", err)
		return nil, err
	}

	metric, err := repo.db.Client.DailyUserMetric.Get(ctx, id)
	if err != nil {
		log.Debugf("[DailyUserMetricRepo] failed to get upserted metric: %v", err)
		return nil, err
	}

	return metric, nil
}

func (repo *DailyUserMetricRepo) CountTotalUsers(ctx *apicontext.ApiContext) (int, error) {
	ctx.Trace()

	if repo.db == nil || repo.db.RawDB == nil {
		return 0, fmt.Errorf("database client is not initialized")
	}

	count, err := repo.db.Client.UserFirstSeen.Query().Count(ctx)
	if err != nil {
		log.Debugf("[DailyUserMetricRepo] count total users failed: %v", err)
		return 0, err
	}
	return count, nil
}

func (repo *DailyUserMetricRepo) CountTotalUsersUntil(ctx *apicontext.ApiContext, boundary time.Time) (int, error) {
	ctx.Trace()

	if repo.db == nil || repo.db.RawDB == nil {
		return 0, fmt.Errorf("database client is not initialized")
	}

	count, err := repo.db.Client.UserFirstSeen.
		Query().
		Where(userfirstseen.FirstSeenAtLT(int(boundary.Unix()))).
		Count(ctx)
	if err != nil {
		log.Debugf("[DailyUserMetricRepo] count total users until %v failed: %v", boundary, err)
		return 0, err
	}
	return count, nil
}

func (repo *DailyUserMetricRepo) CountNewUsers(ctx *apicontext.ApiContext, start, end time.Time) (int, error) {
	ctx.Trace()

	if repo.db == nil || repo.db.RawDB == nil {
		return 0, fmt.Errorf("database client is not initialized")
	}

	count, err := repo.db.Client.UserFirstSeen.
		Query().
		Where(
			userfirstseen.FirstSeenAtGTE(int(start.Unix())),
			userfirstseen.FirstSeenAtLT(int(end.Unix())),
		).
		Count(ctx)
	if err != nil {
		log.Debugf("[DailyUserMetricRepo] count new users failed: %v", err)
		return 0, err
	}
	return count, nil
}

func (repo *DailyUserMetricRepo) CountDAU(ctx *apicontext.ApiContext, day time.Time) (int, error) {
	return repo.countDAUByOS(ctx, day, "")
}

func (repo *DailyUserMetricRepo) CountDAUIOS(ctx *apicontext.ApiContext, day time.Time) (int, error) {
	return repo.countDAUByOS(ctx, day, "ios")
}

func (repo *DailyUserMetricRepo) CountDAUAndroid(ctx *apicontext.ApiContext, day time.Time) (int, error) {
	return repo.countDAUByOS(ctx, day, "android")
}

func (repo *DailyUserMetricRepo) countDAUByOS(ctx *apicontext.ApiContext, day time.Time, os string) (int, error) {
	ctx.Trace()

	if repo.db == nil || repo.db.RawDB == nil {
		return 0, fmt.Errorf("database client is not initialized")
	}

	dateStr := day.Format("2006-01-02")
	dateStrWithTZ := dateStr + " UTC+9"
	query := "SELECT COUNT(DISTINCT s.pubkey) FROM " + repo.gatewayStatsTable() + " s WHERE s.record_date IN ($1, $2)"
	args := []any{dateStr, dateStrWithTZ}
	if os != "" {
		query += " AND s.os = $3"
		args = append(args, os)
	}
	query += " AND " + repo.registeredPubkeyCond("s")

	row := repo.db.RawDB.QueryRowContext(ctx, query, args...)
	var count int
	if err := row.Scan(&count); err != nil {
		log.Debugf("[DailyUserMetricRepo] count dau failed: %v", err)
		return 0, err
	}
	return count, nil
}

// dauDomesticTimezones is the allow-list of user_agent.TimeZoneID that attributes DAU to mainland China.
// Same values as iosDomesticTimezones of the service layer (the repo package does not import service, to avoid a circular dependency).
var dauDomesticTimezones = []string{"Asia/Shanghai", "Asia/Chongqing", "Asia/Urumqi"}

// DAURegionCounts is the regional split result of the day's DAU.
// iOS: mainland = TimeZoneID in the allow-list, the rest (including NULL) = overseas.
// Android: cn_apk = app_name != 'Mosavi' (mainland installation package, including Potato / empty string);
//
//	gp_cn  = app_name == 'Mosavi' and TimeZoneID in the allow-list;
//	overseas = app_name == 'Mosavi' and TimeZoneID not in the allow-list (including NULL).
//
// Android mainland = cn_apk + gp_cn.
type DAURegionCounts struct {
	IOSDomestic     int
	IOSOverseas     int
	AndroidCNAPK    int
	AndroidGPCN     int
	AndroidOverseas int
}

// AndroidDomestic Android mainland = mainland installation package + Google Play mainland time zone.
func (c DAURegionCounts) AndroidDomestic() int { return c.AndroidCNAPK + c.AndroidGPCN }

// Domestic mainland total across all platforms.
func (c DAURegionCounts) Domestic() int { return c.IOSDomestic + c.AndroidDomestic() }

// Overseas overseas total across all platforms.
func (c DAURegionCounts) Overseas() int { return c.IOSOverseas + c.AndroidOverseas }

// CountDAURegionSplit returns the regional split of the day's DAU in one query (the various ios/android definitions).
// It reuses the existing record_date filter + the ix_udifs_record_date_type_os index; the jsonb TimeZoneID
// only applies to the few thousand rows of the day left after the index narrows the range (still fast when measured in production with the jsonb filter added, so no new index / GIN is needed).
func (repo *DailyUserMetricRepo) CountDAURegionSplit(ctx *apicontext.ApiContext, day time.Time) (DAURegionCounts, error) {
	ctx.Trace()

	var out DAURegionCounts
	if repo.db == nil || repo.db.RawDB == nil {
		return out, fmt.Errorf("database client is not initialized")
	}

	dateStr := day.Format("2006-01-02")
	dateStrWithTZ := dateStr + " UTC+9"

	// Placeholders of the mainland time zone IN list: $3, $4, ... ($1/$2 are record_date)
	tzPlaceholders := make([]string, len(dauDomesticTimezones))
	args := []any{dateStr, dateStrWithTZ}
	for i, tz := range dauDomesticTimezones {
		tzPlaceholders[i] = fmt.Sprintf("$%d", i+3)
		args = append(args, tz)
	}
	tzIn := strings.Join(tzPlaceholders, ", ")

	// Use COUNT(DISTINCT pubkey) FILTER(...) to compute all definitions in one pass.
	// Overseas is expressed as "all three time zones IS DISTINCT FROM" (NULL also counts as non-mainland).
	tzNotDomestic := make([]string, len(dauDomesticTimezones))
	for i := range dauDomesticTimezones {
		tzNotDomestic[i] = fmt.Sprintf("user_agent->>'TimeZoneID' IS DISTINCT FROM $%d", i+3)
	}
	tzNotDomesticExpr := strings.Join(tzNotDomestic, " AND ")

	query := fmt.Sprintf(`SELECT
  COUNT(DISTINCT pubkey) FILTER (WHERE os = 'ios' AND user_agent->>'TimeZoneID' IN (%[1]s)) AS ios_domestic,
  COUNT(DISTINCT pubkey) FILTER (WHERE os = 'ios' AND (%[2]s)) AS ios_overseas,
  COUNT(DISTINCT pubkey) FILTER (WHERE os = 'android' AND app_name <> 'Mosavi') AS android_cn_apk,
  COUNT(DISTINCT pubkey) FILTER (WHERE os = 'android' AND app_name = 'Mosavi' AND user_agent->>'TimeZoneID' IN (%[1]s)) AS android_gp_cn,
  COUNT(DISTINCT pubkey) FILTER (WHERE os = 'android' AND app_name = 'Mosavi' AND (%[2]s)) AS android_overseas
FROM %[3]s s
WHERE s.record_date IN ($1, $2)
  AND %[4]s`, tzIn, tzNotDomesticExpr, repo.gatewayStatsTable(), repo.registeredPubkeyCond("s"))

	row := repo.db.RawDB.QueryRowContext(ctx, query, args...)
	if err := row.Scan(&out.IOSDomestic, &out.IOSOverseas, &out.AndroidCNAPK, &out.AndroidGPCN, &out.AndroidOverseas); err != nil {
		log.Debugf("[DailyUserMetricRepo] count dau region split failed: %v", err)
		return DAURegionCounts{}, err
	}
	return out, nil
}

// CountActiveUsersByDateRange counts distinct active users in the given date range [startDate, endDate].
// The os parameter filters by platform: "ios", "android", or "" for all platforms.
// It queries <gateway schema>.user_daily_identity_first_stats with type='launch',
// counting only registered pubkeys (see registeredPubkeyCond).
func (repo *DailyUserMetricRepo) CountActiveUsersByDateRange(ctx *apicontext.ApiContext, startDate, endDate string, os string) (int, error) {
	ctx.Trace()

	if repo.db == nil || repo.db.RawDB == nil {
		return 0, fmt.Errorf("database client is not initialized")
	}

	// Build date list: for each date in range, include both plain and UTC+9 formats
	start, err := time.Parse("2006-01-02", startDate)
	if err != nil {
		return 0, fmt.Errorf("invalid start date: %v", err)
	}
	end, err := time.Parse("2006-01-02", endDate)
	if err != nil {
		return 0, fmt.Errorf("invalid end date: %v", err)
	}
	if start.After(end) {
		return 0, nil
	}

	dates := make([]string, 0)
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		ds := d.Format("2006-01-02")
		dates = append(dates, ds, ds+" UTC+9")
	}

	// Build parameterized query
	placeholders := make([]string, len(dates))
	args := make([]any, len(dates))
	for i, d := range dates {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		args[i] = d
	}

	query := fmt.Sprintf(
		"SELECT COUNT(DISTINCT s.pubkey) FROM %s s WHERE s.type = 'launch' AND s.record_date IN (%s)",
		repo.gatewayStatsTable(), strings.Join(placeholders, ", "),
	)
	if os != "" {
		args = append(args, os)
		query += fmt.Sprintf(" AND s.os = $%d", len(args))
	} else {
		query += " AND s.os IN ('ios', 'android')"
	}
	query += " AND " + repo.registeredPubkeyCond("s")

	row := repo.db.RawDB.QueryRowContext(ctx, query, args...)
	var count int
	if err := row.Scan(&count); err != nil {
		log.Debugf("[DailyUserMetricRepo] count active users by date range failed: %v", err)
		return 0, err
	}
	return count, nil
}

func (repo *DailyUserMetricRepo) InsertUserFirstSeenFromEvents(ctx *apicontext.ApiContext, start, end time.Time) (int64, error) {
	ctx.Trace()

	if repo.db == nil || repo.db.RawDB == nil {
		return 0, fmt.Errorf("database client is not initialized")
	}

	createdAtIsUnix, err := repo.createdAtIsUnix(ctx)
	if err != nil {
		return 0, err
	}

	insertedAt := time.Now().Unix()
	var args []any
	var query string
	if createdAtIsUnix {
		startUnix := start.Unix()
		endUnix := end.Unix()
		log.Debugf("[DailyUserMetricRepo] InsertUserFirstSeenFromEvents window unix=%d..%d (%s..%s)",
			startUnix, endUnix, start.Format(time.RFC3339), end.Format(time.RFC3339))
		query = `
WITH new_pubkeys AS (
    SELECT DISTINCT pubkey
    FROM {relay_schema}.event
    WHERE kind = 0 AND created_at >= $1 AND created_at < $2
      AND NOT EXISTS (
          SELECT 1 FROM %s u
          WHERE u.pubkey = {relay_schema}.event.pubkey
      )
),
first_seen AS (
    SELECT e.pubkey, MIN(e.created_at) AS first_seen_at
    FROM {relay_schema}.event e
    JOIN new_pubkeys n ON n.pubkey = e.pubkey
    WHERE e.kind != 1059
    GROUP BY e.pubkey
)
SELECT pubkey, first_seen_at, $3 FROM first_seen`
		args = []any{startUnix, endUnix, insertedAt}
	} else {
		log.Debugf("[DailyUserMetricRepo] InsertUserFirstSeenFromEvents window time=%s..%s", start.Format(time.RFC3339), end.Format(time.RFC3339))
		query = `
WITH new_pubkeys AS (
    SELECT DISTINCT pubkey
    FROM {relay_schema}.event
    WHERE kind = 0 AND created_at >= $1 AND created_at < $2
      AND NOT EXISTS (
          SELECT 1 FROM %s u
          WHERE u.pubkey = {relay_schema}.event.pubkey
      )
),
first_seen AS (
    SELECT e.pubkey, MIN(EXTRACT(EPOCH FROM e.created_at))::int AS first_seen_at
    FROM {relay_schema}.event e
    JOIN new_pubkeys n ON n.pubkey = e.pubkey
    WHERE e.kind != 1059
    GROUP BY e.pubkey
)
SELECT pubkey, first_seen_at, $3 FROM first_seen`
		// Convert to UTC to ensure consistent timezone handling
		startUTC := start.UTC()
		endUTC := end.UTC()
		args = []any{startUTC, endUTC, insertedAt}
	}

	insertSQL := fmt.Sprintf(
		"INSERT INTO %s (pubkey, first_seen_at, inserted_at) %s ON CONFLICT (pubkey) DO NOTHING RETURNING pubkey",
		repo.userFirstSeenTable,
		repo.schemas.sql(fmt.Sprintf(query, repo.userFirstSeenTable)),
	)

	rows, err := repo.db.RawDB.QueryContext(ctx, insertSQL, args...)
	if err != nil {
		log.Debugf("[DailyUserMetricRepo] insert user_first_seen failed: %v", err)
		return 0, err
	}
	defer rows.Close()

	var inserted int64
	for rows.Next() {
		inserted++
	}
	log.Infof("[DailyUserMetricRepo] insert user_first_seen %s..%s inserted=%d", start.Format(time.RFC3339), end.Format(time.RFC3339), inserted)
	if err := rows.Err(); err != nil {
		return 0, err
	}

	return inserted, nil
}

func (repo *DailyUserMetricRepo) createdAtIsUnix(ctx *apicontext.ApiContext) (bool, error) {
	repo.createdAtTypeLock.Lock()
	if repo.createdAtIsUnixOK != nil {
		value := *repo.createdAtIsUnixOK
		repo.createdAtTypeLock.Unlock()
		return value, nil
	}
	repo.createdAtTypeLock.Unlock()

	if repo.db == nil || repo.db.RawDB == nil {
		return false, fmt.Errorf("database client is not initialized")
	}

	var dataType string
	err := repo.db.RawDB.QueryRowContext(ctx, `
SELECT data_type
FROM information_schema.columns
WHERE table_schema = $1 AND table_name = 'event' AND column_name = 'created_at'`, repo.schemas.relaySchema()).Scan(&dataType)
	if err != nil {
		return false, err
	}

	isUnix := false
	switch {
	case strings.Contains(dataType, "int"),
		strings.Contains(dataType, "numeric"):
		isUnix = true
	}

	repo.createdAtTypeLock.Lock()
	repo.createdAtIsUnixOK = &isUnix
	repo.createdAtTypeLock.Unlock()

	return isUnix, nil
}
