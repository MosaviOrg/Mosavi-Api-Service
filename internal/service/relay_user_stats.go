package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
)

// httpDoer is an interface for making HTTP requests, allowing test injection.
type httpDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

// RelayUserStatsService handles relay based user stats.
type RelayUserStatsService struct {
	repo       *repo.DailyUserMetricRepo
	config     config.Env
	httpClient httpDoer
}

type RelayUserStats struct {
	BaseDate         string
	TotalUsers       int
	NewUsers         int
	DailyActiveUsers int

	TotalUsersIOS       int
	NewUsersIOS         int
	DailyActiveUsersIOS int

	TotalUsersAndroid       int
	NewUsersAndroid         int
	DailyActiveUsersAndroid int

	ComparisonData []RelayUserStatsComparison

	WeeklyActiveUsers  []WeeklyActiveUsers
	MonthlyActiveUsers []MonthlyActiveUsers

	// Raw data from Countly and PostHog
	CountlyNewUsersIOSBefore1_8     int
	CountlyNewUsersAndroidBefore1_8 int
	CountlyNewUsersIOSSince1_8      int
	CountlyNewUsersAndroidSince1_8  int
	PostHogNewUsersIOS              int
	PostHogNewUsersAndroid          int
	PostHogNewUsersAndroidOverseas  int
	PostHogNewUsersAndroidDomestic  int
	PostHogNewUsersIOSDomestic      int
	PostHogNewUsersIOSOverseas      int

	// DAU mainland / overseas split
	DauDomestic        int
	DauOverseas        int
	DauIOSDomestic     int
	DauIOSOverseas     int
	DauAndroidDomestic int
	DauAndroidOverseas int
	DauAndroidCNAPK    int
	DauAndroidGPCN     int
}

type RelayUserStatsComparison struct {
	Date                    string
	DailyActiveUsersIOS     int
	DailyActiveUsersAndroid int
	DailyActiveUsers        int
	NewUsers                int
}

type WeeklyActiveUsers struct {
	WeekStart  string
	WeekEnd    string
	WAU        int
	WAUIOS     int
	WAUAndroid int
}

type MonthlyActiveUsers struct {
	Month      string
	MAU        int
	MAUIOS     int
	MAUAndroid int
}

func NewRelayUserStatsService(repo *repo.DailyUserMetricRepo, config config.Env) *RelayUserStatsService {
	return &RelayUserStatsService{
		repo:   repo,
		config: config,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// GetRelayUserStats returns total users, new users and daily active users.
func (s *RelayUserStatsService) GetRelayUserStats(ctx *apicontext.ApiContext, dateStr string) (*RelayUserStats, error) {
	ctx.Trace()

	targetStart := s.dayStart(dateStr)

	metric, err := s.repo.GetMetricByDay(ctx, targetStart)
	if err != nil {
		if !ent.IsNotFound(err) {
			return nil, xerror.WithCause(xerror.RelayUserStatQueryFailure, fmt.Errorf("[RelayUserStats] query stat: %w", err))
		}
	}

	totalUsers := 0
	newUsers := 0
	newUsersIOS := 0
	newUsersAndroidRaw := 0
	totalUsersIOS := 0
	totalUsersAndroid := 0
	dauUsers := 0
	dauUsersIOS := 0
	dauUsersAndroid := 0
	countlyLegacyIOS := 0
	countlyLegacyAndroid := 0
	countlySinceIOS := 0
	countlySinceAndroid := 0
	posthogIOS := 0
	posthogAndroid := 0
	posthogAndroidOverseas := 0
	posthogAndroidDomestic := 0
	posthogIOSDomestic := 0
	posthogIOSOverseas := 0
	dauDomestic := 0
	dauOverseas := 0
	dauIOSDomestic := 0
	dauIOSOverseas := 0
	dauAndroidDomestic := 0
	dauAndroidOverseas := 0
	dauAndroidCNAPK := 0
	dauAndroidGPCN := 0

	if metric == nil {
		// New users come only from PostHog: Countly has been permanently retired, and the countly_* fields are fixed at 0 (historical dates still read the original values in the database).
		// A PostHog fetch failure must fail the whole operation: treating "could not fetch" as 0 would pollute storage and reporting (it once caused new-user numbers to be zeroed)
		var fetchErr error
		posthogIOS, posthogAndroid, posthogAndroidOverseas, posthogAndroidDomestic, posthogIOSDomestic, posthogIOSOverseas, fetchErr = s.fetchPostHogNewUsers(ctx, targetStart)
		if fetchErr != nil {
			return nil, xerror.WithCause(xerror.RelayUserStatSourceFetchFailure, fmt.Errorf("[RelayUserStats] posthog fetch, stats compute aborted: %w", fetchErr))
		}

		newUsersIOS = posthogIOS
		newUsersAndroidRaw = posthogAndroid
		newUsers = newUsersIOS + newUsersAndroidRaw

		prevMetric, err := s.repo.GetMetricByDay(ctx, targetStart.Add(-24*time.Hour))
		if err != nil && !ent.IsNotFound(err) {
			log.Warnf("[RelayUserStats] failed to query previous metric: %s", log.SafeErr(err))
		}
		if prevMetric != nil {
			totalUsers = prevMetric.TotalUsersApp + newUsers
			totalUsersIOS = prevMetric.TotalUsersIos + newUsersIOS
			// Aligned with RefreshDailyRelayUserStats: the Android cumulative total uses "previous day's cumulative total + the day's Android new users",
			// and no longer back-derives it as totalUsers - totalUsersIOS (back-deriving would be polluted by an inflated iOS value, zeroing Android)
			totalUsersAndroid = prevMetric.TotalUsersAndroid + newUsersAndroidRaw
			if totalUsersAndroid < 0 {
				totalUsersAndroid = 0
			}
		} else {
			totalUsers = newUsers
			totalUsersIOS = newUsersIOS
			totalUsersAndroid = newUsersAndroidRaw
		}

		dauUsersIOS, err = s.repo.CountDAUIOS(ctx, targetStart)
		if err != nil {
			log.Warnf("[RelayUserStats] failed to count ios dau: %s", log.SafeErr(err))
		}
		dauUsersAndroid, err = s.repo.CountDAUAndroid(ctx, targetStart)
		if err != nil {
			log.Warnf("[RelayUserStats] failed to count android dau: %s", log.SafeErr(err))
		}
		dauUsers = dauUsersIOS + dauUsersAndroid

		// DAU mainland / overseas split: one query fetches all definitions, then the totals are derived
		if rc, err := s.repo.CountDAURegionSplit(ctx, targetStart); err != nil {
			log.Warnf("[RelayUserStats] failed to count dau region split: %s", log.SafeErr(err))
		} else {
			dauIOSDomestic = rc.IOSDomestic
			dauIOSOverseas = rc.IOSOverseas
			dauAndroidCNAPK = rc.AndroidCNAPK
			dauAndroidGPCN = rc.AndroidGPCN
			dauAndroidOverseas = rc.AndroidOverseas
			dauAndroidDomestic = rc.AndroidDomestic()
			dauDomestic = rc.Domestic()
			dauOverseas = rc.Overseas()
		}

	} else {
		newUsers = metric.NewUsersApp
		newUsersIOS = metric.NewUsersIos
		newUsersAndroidRaw = metric.NewUsersAndroid
		totalUsers = metric.TotalUsersApp
		totalUsersIOS = metric.TotalUsersIos
		totalUsersAndroid = metric.TotalUsersAndroid
		dauUsers = metric.DauApp
		dauUsersIOS = metric.DauIos
		dauUsersAndroid = metric.DauAndroid
		countlyLegacyIOS = metric.CountlyNewUsersIosBefore18
		countlyLegacyAndroid = metric.CountlyNewUsersAndroidBefore18
		countlySinceIOS = metric.CountlyNewUsersIosSince18
		countlySinceAndroid = metric.CountlyNewUsersAndroidSince18
		posthogIOS = metric.PosthogNewUsersIos
		posthogAndroid = metric.PosthogNewUsersAndroid
		posthogAndroidOverseas = metric.PosthogNewUsersAndroidOverseas
		posthogAndroidDomestic = metric.PosthogNewUsersAndroidDomestic
		posthogIOSDomestic = metric.PosthogNewUsersIosDomestic
		posthogIOSOverseas = metric.PosthogNewUsersIosOverseas
		dauDomestic = metric.DauDomestic
		dauOverseas = metric.DauOverseas
		dauIOSDomestic = metric.DauIosDomestic
		dauIOSOverseas = metric.DauIosOverseas
		dauAndroidDomestic = metric.DauAndroidDomestic
		dauAndroidOverseas = metric.DauAndroidOverseas
		dauAndroidCNAPK = metric.DauAndroidCnApk
		dauAndroidGPCN = metric.DauAndroidGpCn
	}

	if metric == nil {
		if _, err := s.repo.UpsertMetric(
			ctx,
			repo.DailyUserMetricUpsertInput{
				Day:                             targetStart,
				TotalUsers:                      totalUsers,
				NewUsers:                        newUsers,
				DauUsers:                        dauUsers,
				TotalUsersIOS:                   totalUsersIOS,
				NewUsersIOS:                     newUsersIOS,
				DauUsersIOS:                     dauUsersIOS,
				TotalUsersAndroid:               totalUsersAndroid,
				NewUsersAndroid:                 newUsersAndroidRaw,
				DauUsersAndroid:                 dauUsersAndroid,
				CountlyNewUsersIOSBefore1_8:     countlyLegacyIOS,
				CountlyNewUsersAndroidBefore1_8: countlyLegacyAndroid,
				CountlyNewUsersIOSSince1_8:      countlySinceIOS,
				CountlyNewUsersAndroidSince1_8:  countlySinceAndroid,
				PosthogNewUsersIOS:              posthogIOS,
				PosthogNewUsersAndroid:          posthogAndroid,
				PosthogNewUsersAndroidOverseas:  posthogAndroidOverseas,
				PosthogNewUsersAndroidDomestic:  posthogAndroidDomestic,
				PosthogNewUsersIOSDomestic:      posthogIOSDomestic,
				PosthogNewUsersIOSOverseas:      posthogIOSOverseas,
				DauDomestic:                     dauDomestic,
				DauOverseas:                     dauOverseas,
				DauIOSDomestic:                  dauIOSDomestic,
				DauIOSOverseas:                  dauIOSOverseas,
				DauAndroidDomestic:              dauAndroidDomestic,
				DauAndroidOverseas:              dauAndroidOverseas,
				DauAndroidCNAPK:                 dauAndroidCNAPK,
				DauAndroidGPCN:                  dauAndroidGPCN,
			},
		); err != nil {
			return nil, xerror.WithCause(xerror.RelayUserStatUpsertFailure, fmt.Errorf("[RelayUserStats] upsert today metric: %w", err))
		}
	}

	// Android new users use the raw PostHog value directly (for historical dates, the merged-definition value in the database),
	// and no longer back-derive it as newUsers - newUsersIOS (back-deriving would be polluted by an inflated iOS value, zeroing Android)
	newUsersAndroid := newUsersAndroidRaw
	if newUsersAndroid < 0 {
		newUsersAndroid = 0
	}

	comparisonData := s.buildComparisonData(ctx, targetStart)
	wauData := s.buildWAUData(ctx, targetStart)
	mauData := s.buildMAUData(ctx, targetStart)

	return &RelayUserStats{
		BaseDate:                        targetStart.Format("2006-01-02"),
		TotalUsers:                      totalUsers,
		NewUsers:                        newUsers,
		DailyActiveUsers:                dauUsers,
		TotalUsersIOS:                   totalUsersIOS,
		NewUsersIOS:                     newUsersIOS,
		DailyActiveUsersIOS:             dauUsersIOS,
		TotalUsersAndroid:               totalUsersAndroid,
		NewUsersAndroid:                 newUsersAndroid,
		DailyActiveUsersAndroid:         dauUsersAndroid,
		ComparisonData:                  comparisonData,
		WeeklyActiveUsers:               wauData,
		MonthlyActiveUsers:              mauData,
		CountlyNewUsersIOSBefore1_8:     countlyLegacyIOS,
		CountlyNewUsersAndroidBefore1_8: countlyLegacyAndroid,
		CountlyNewUsersIOSSince1_8:      countlySinceIOS,
		CountlyNewUsersAndroidSince1_8:  countlySinceAndroid,
		PostHogNewUsersIOS:              posthogIOS,
		PostHogNewUsersAndroid:          posthogAndroid,
		PostHogNewUsersAndroidOverseas:  posthogAndroidOverseas,
		PostHogNewUsersAndroidDomestic:  posthogAndroidDomestic,
		PostHogNewUsersIOSDomestic:      posthogIOSDomestic,
		PostHogNewUsersIOSOverseas:      posthogIOSOverseas,
		DauDomestic:                     dauDomestic,
		DauOverseas:                     dauOverseas,
		DauIOSDomestic:                  dauIOSDomestic,
		DauIOSOverseas:                  dauIOSOverseas,
		DauAndroidDomestic:              dauAndroidDomestic,
		DauAndroidOverseas:              dauAndroidOverseas,
		DauAndroidCNAPK:                 dauAndroidCNAPK,
		DauAndroidGPCN:                  dauAndroidGPCN,
	}, nil
}

func (s *RelayUserStatsService) buildComparisonData(ctx *apicontext.ApiContext, baseDay time.Time) []RelayUserStatsComparison {
	comparisons := make([]RelayUserStatsComparison, 0, 3)
	for i := 1; i <= 3; i++ {
		day := baseDay.Add(-time.Duration(i) * 24 * time.Hour)
		dayEnd := day.Add(24 * time.Hour)

		newUsers := 0
		dau := 0
		dauIOS := 0
		dauAndroid := 0

		metric, err := s.repo.GetMetricByDay(ctx, day)
		if err != nil {
			if !ent.IsNotFound(err) {
				log.Warnf("[RelayUserStats] failed to query comparison metric: %s", log.SafeErr(err))
			}
		}

		if metric != nil {
			newUsers = metric.NewUsersApp
			dau = metric.DauApp
			dauIOS = metric.DauIos
			dauAndroid = metric.DauAndroid
		} else {
			if count, err := s.repo.CountNewUsers(ctx, day, dayEnd); err == nil {
				newUsers = count
			} else {
				log.Warnf("[RelayUserStats] failed to count comparison new users: %s", log.SafeErr(err))
			}
			if count, err := s.repo.CountDAUIOS(ctx, day); err == nil {
				dauIOS = count
			} else {
				log.Warnf("[RelayUserStats] failed to count comparison ios dau: %s", log.SafeErr(err))
			}
			if count, err := s.repo.CountDAUAndroid(ctx, day); err == nil {
				dauAndroid = count
			} else {
				log.Warnf("[RelayUserStats] failed to count comparison android dau: %s", log.SafeErr(err))
			}
			dau = dauIOS + dauAndroid
		}

		comparisons = append(comparisons, RelayUserStatsComparison{
			Date:                    day.Format("2006-01-02"),
			DailyActiveUsersIOS:     dauIOS,
			DailyActiveUsersAndroid: dauAndroid,
			DailyActiveUsers:        dau,
			NewUsers:                newUsers,
		})
	}

	return comparisons
}

// buildWAUData returns WAU data for the last 5 completed weeks before baseDay.
// A completed week is Monday 00:00 ~ Sunday 23:59:59 (JST).
func (s *RelayUserStatsService) buildWAUData(ctx *apicontext.ApiContext, baseDay time.Time) []WeeklyActiveUsers {
	// Find the most recent completed Sunday (i.e., the Sunday before or on baseDay's previous day)
	// baseDay is the stats target date. We need completed weeks only.
	// weekday: Monday=1 ... Sunday=0
	// Find last Sunday that is strictly before baseDay
	d := baseDay.AddDate(0, 0, -1) // yesterday relative to baseDay
	for d.Weekday() != time.Sunday {
		d = d.AddDate(0, 0, -1)
	}
	lastSunday := d

	results := make([]WeeklyActiveUsers, 0, 5)
	for i := 0; i < 5; i++ {
		weekEnd := lastSunday.AddDate(0, 0, -7*i)
		weekStart := weekEnd.AddDate(0, 0, -6) // Monday

		startStr := weekStart.Format("2006-01-02")
		endStr := weekEnd.Format("2006-01-02")

		wau, err := s.repo.CountActiveUsersByDateRange(ctx, startStr, endStr, "")
		if err != nil {
			log.Warnf("[RelayUserStats] failed to count WAU for %s~%s: %s", startStr, endStr, log.SafeErr(err))
		}
		wauIOS, err := s.repo.CountActiveUsersByDateRange(ctx, startStr, endStr, "ios")
		if err != nil {
			log.Warnf("[RelayUserStats] failed to count WAU iOS for %s~%s: %s", startStr, endStr, log.SafeErr(err))
		}
		wauAndroid, err := s.repo.CountActiveUsersByDateRange(ctx, startStr, endStr, "android")
		if err != nil {
			log.Warnf("[RelayUserStats] failed to count WAU Android for %s~%s: %s", startStr, endStr, log.SafeErr(err))
		}

		results = append(results, WeeklyActiveUsers{
			WeekStart:  startStr,
			WeekEnd:    endStr,
			WAU:        wau,
			WAUIOS:     wauIOS,
			WAUAndroid: wauAndroid,
		})
	}

	return results
}

// buildMAUData returns MAU data for the last 3 completed months before baseDay.
// A completed month is the 1st ~ last day of a calendar month (JST).
func (s *RelayUserStatsService) buildMAUData(ctx *apicontext.ApiContext, baseDay time.Time) []MonthlyActiveUsers {
	// Starting from the month before the month of baseDay, go back 3 full calendar months.
	// Whatever day baseDay is, the current month is regarded as not yet ended and is not included in the statistics.
	year, month, _ := baseDay.Date()
	loc := baseDay.Location()

	// First day of baseDay's month
	currentMonthStart := time.Date(year, month, 1, 0, 0, 0, 0, loc)

	results := make([]MonthlyActiveUsers, 0, 3)
	for i := 1; i <= 3; i++ {
		// i months before current month
		monthStart := currentMonthStart.AddDate(0, -i, 0)
		monthEnd := monthStart.AddDate(0, 1, -1) // last day of that month

		startStr := monthStart.Format("2006-01-02")
		endStr := monthEnd.Format("2006-01-02")
		monthLabel := monthStart.Format("2006-01")

		mau, err := s.repo.CountActiveUsersByDateRange(ctx, startStr, endStr, "")
		if err != nil {
			log.Warnf("[RelayUserStats] failed to count MAU for %s: %s", monthLabel, log.SafeErr(err))
		}
		mauIOS, err := s.repo.CountActiveUsersByDateRange(ctx, startStr, endStr, "ios")
		if err != nil {
			log.Warnf("[RelayUserStats] failed to count MAU iOS for %s: %s", monthLabel, log.SafeErr(err))
		}
		mauAndroid, err := s.repo.CountActiveUsersByDateRange(ctx, startStr, endStr, "android")
		if err != nil {
			log.Warnf("[RelayUserStats] failed to count MAU Android for %s: %s", monthLabel, log.SafeErr(err))
		}

		results = append(results, MonthlyActiveUsers{
			Month:      monthLabel,
			MAU:        mau,
			MAUIOS:     mauIOS,
			MAUAndroid: mauAndroid,
		})
	}

	return results
}

func (s *RelayUserStatsService) dayStart(dateStr string) time.Time {
	loc := time.Local
	if s.config.Sql.Timezone != "" {
		if loaded, err := time.LoadLocation(s.config.Sql.Timezone); err == nil {
			loc = loaded
		} else {
			log.Warnf("[RelayUserStats] load timezone failed, fallback to local: %s", log.SafeErr(err))
		}
	}

	if dateStr != "" {
		if t, err := time.ParseInLocation("2006-01-02", dateStr, loc); err == nil {
			return t
		}
		log.Debugf("[RelayUserStats] invalid date format %q, falling back to the default day", dateStr)
	}

	now := time.Now().In(loc).Add(-24 * time.Hour)
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
}

// RefreshHourlyUserFirstSeen handles hourly user first seen data processing.
// When isStartup is true, it processes from start of today to current time.
// When isStartup is false, it processes the previous hour.
func (s *RelayUserStatsService) RefreshHourlyUserFirstSeen(ctx *apicontext.ApiContext, isStartup bool) error {
	ctx.Trace()

	loc := time.Local
	if s.config.Sql.Timezone != "" {
		if loaded, err := time.LoadLocation(s.config.Sql.Timezone); err == nil {
			loc = loaded
		} else {
			log.Warnf("[RelayUserStatsService] load timezone failed, fallback to local: %s", log.SafeErr(err))
		}
	}

	// Get current time in the specified timezone
	now := time.Now().In(loc)

	var start, end time.Time
	if isStartup {
		// On startup, process from start of today to current time
		start = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
		end = now
		log.Infof("[RelayUserStatsService] RefreshHourlyUserFirstSeen (startup) processing window: %s to %s", start.Format(time.RFC3339), end.Format(time.RFC3339))
	} else {
		// For scheduled runs, process the previous hour
		currentHour := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), 0, 0, 0, loc)
		start = currentHour.Add(-1 * time.Hour)
		end = currentHour
		log.Infof("[RelayUserStatsService] RefreshHourlyUserFirstSeen (scheduled) processing window: %s to %s", start.Format(time.RFC3339), end.Format(time.RFC3339))
	}

	if _, err := s.repo.InsertUserFirstSeenFromEvents(ctx, start, end); err != nil {
		return fmt.Errorf("insert user first seen for %s to %s: %w", start.Format(time.RFC3339), end.Format(time.RFC3339), err) // logged by the cron runner
	}

	return nil
}

func (s *RelayUserStatsService) RefreshDailyRelayUserStats(ctx *apicontext.ApiContext) error {
	ctx.Trace()

	start := s.dayStart("")

	// New users come only from PostHog: Countly has been permanently retired, and the countly_* fields are always stored as 0.
	// A PostHog fetch failure must abort the refresh and keep the old values in the database: storing "could not fetch" as 0 would zero existing statistics
	posthogIOS, posthogAndroid, posthogAndroidOverseas, posthogAndroidDomestic, posthogIOSDomestic, posthogIOSOverseas, err := s.fetchPostHogNewUsers(ctx, start)
	if err != nil {
		return fmt.Errorf("posthog fetch, daily refresh aborted: %w", err) // logged by the cron runner
	}

	iosCount := posthogIOS
	androidCount := posthogAndroid
	newUsers := iosCount + androidCount

	prevMetric, err := s.repo.GetMetricByDay(ctx, start.Add(-24*time.Hour))
	if err != nil && !ent.IsNotFound(err) {
		return err
	}

	totalUsers := newUsers
	totalUsersIOS := iosCount
	totalUsersAndroid := androidCount
	if prevMetric != nil {
		totalUsers = prevMetric.TotalUsersApp + newUsers
		totalUsersIOS = prevMetric.TotalUsersIos + iosCount
		totalUsersAndroid = prevMetric.TotalUsersAndroid + androidCount
	}
	if totalUsersAndroid < 0 {
		totalUsersAndroid = 0
	}

	dauUsersIOS, err := s.repo.CountDAUIOS(ctx, start)
	if err != nil {
		log.Warnf("[RelayUserStats] failed to count ios dau: %s", log.SafeErr(err))
	}
	dauUsersAndroid, err := s.repo.CountDAUAndroid(ctx, start)
	if err != nil {
		log.Warnf("[RelayUserStats] failed to count android dau: %s", log.SafeErr(err))
	}
	dauUsers := dauUsersIOS + dauUsersAndroid

	// DAU mainland / overseas split
	dauDomestic, dauOverseas := 0, 0
	dauIOSDomestic, dauIOSOverseas := 0, 0
	dauAndroidDomestic, dauAndroidOverseas := 0, 0
	dauAndroidCNAPK, dauAndroidGPCN := 0, 0
	if rc, err := s.repo.CountDAURegionSplit(ctx, start); err != nil {
		log.Warnf("[RelayUserStats] failed to count dau region split: %s", log.SafeErr(err))
	} else {
		dauIOSDomestic = rc.IOSDomestic
		dauIOSOverseas = rc.IOSOverseas
		dauAndroidCNAPK = rc.AndroidCNAPK
		dauAndroidGPCN = rc.AndroidGPCN
		dauAndroidOverseas = rc.AndroidOverseas
		dauAndroidDomestic = rc.AndroidDomestic()
		dauDomestic = rc.Domestic()
		dauOverseas = rc.Overseas()
	}

	// Guard: refuse to overwrite an existing non-zero new-user value in the database with 0. Normally a recomputed result should not go from non-zero to 0,
	// and such a case is almost certainly a silent failure of the upstream data source, so it is better to keep the old value and raise an alert
	existing, err := s.repo.GetMetricByDay(ctx, start)
	if err != nil && !ent.IsNotFound(err) {
		return err
	}
	if existing != nil && existing.NewUsersApp > 0 && newUsers == 0 {
		log.Errorf("[RelayUserStats] refuse zero overwrite for %s: existing new_users=%d, recomputed=0 (suspected source failure)",
			start.Format("2006-01-02"), existing.NewUsersApp)
		return nil
	}

	if _, err := s.repo.UpsertMetric(
		ctx,
		repo.DailyUserMetricUpsertInput{
			Day:                             start,
			TotalUsers:                      totalUsers,
			NewUsers:                        newUsers,
			DauUsers:                        dauUsers,
			TotalUsersIOS:                   totalUsersIOS,
			NewUsersIOS:                     iosCount,
			DauUsersIOS:                     dauUsersIOS,
			TotalUsersAndroid:               totalUsersAndroid,
			NewUsersAndroid:                 androidCount,
			DauUsersAndroid:                 dauUsersAndroid,
			CountlyNewUsersIOSBefore1_8:     0,
			CountlyNewUsersAndroidBefore1_8: 0,
			CountlyNewUsersIOSSince1_8:      0,
			CountlyNewUsersAndroidSince1_8:  0,
			PosthogNewUsersIOS:              posthogIOS,
			PosthogNewUsersAndroid:          posthogAndroid,
			PosthogNewUsersAndroidOverseas:  posthogAndroidOverseas,
			PosthogNewUsersAndroidDomestic:  posthogAndroidDomestic,
			PosthogNewUsersIOSDomestic:      posthogIOSDomestic,
			PosthogNewUsersIOSOverseas:      posthogIOSOverseas,
			DauDomestic:                     dauDomestic,
			DauOverseas:                     dauOverseas,
			DauIOSDomestic:                  dauIOSDomestic,
			DauIOSOverseas:                  dauIOSOverseas,
			DauAndroidDomestic:              dauAndroidDomestic,
			DauAndroidOverseas:              dauAndroidOverseas,
			DauAndroidCNAPK:                 dauAndroidCNAPK,
			DauAndroidGPCN:                  dauAndroidGPCN,
		},
	); err != nil {
		return err
	}

	return nil
}

// postHogQueryRequest represents a PostHog HogQL query request.
type postHogQueryRequest struct {
	Query postHogQuery `json:"query"`
}

type postHogQuery struct {
	Kind  string `json:"kind"`
	Query string `json:"query"`
}

// postHogQueryResponse represents a PostHog HogQL query response.
type postHogQueryResponse struct {
	Results [][]json.RawMessage `json:"results"`
	Columns []string            `json:"columns"`
}

// iosDomesticTimezones is the allow-list of $timezone that attributes iOS new users to mainland China.
// A match counts as domestic, and the rest (including an empty $timezone) count as overseas.
var iosDomesticTimezones = []string{"Asia/Chongqing", "Asia/Shanghai", "Asia/Urumqi"}

// fetchPostHogNewUsers fetches new user counts from PostHog for app versions >=1.8.0.
// Android is further split by $app_namespace: io.mosavi.android counts as overseas and the rest count as domestic.
// iOS is further split by the $timezone of the app_signup event: a match in iosDomesticTimezones counts as domestic,
// and the rest (including an empty $timezone) count as overseas. iosDomestic + iosOverseas == iosCount.
// PostHog not configured is treated as the feature being off and returns 0; configured but the request failed must return an error, and callers must not use a failure as 0.
func (s *RelayUserStatsService) fetchPostHogNewUsers(ctx *apicontext.ApiContext, day time.Time) (iosCount, androidCount, androidOverseas, androidDomestic, iosDomestic, iosOverseas int, err error) {
	cfg := s.config.PostHog
	if cfg.BaseURL == "" || cfg.ApiKey == "" || cfg.ProjectID == "" {
		return 0, 0, 0, 0, 0, 0, nil
	}

	// Build the mainland time zone IN list: 'Asia/Shanghai', ...
	tzList := make([]string, len(iosDomesticTimezones))
	for i, tz := range iosDomesticTimezones {
		tzList[i] = "'" + tz + "'"
	}
	domesticTzIn := strings.Join(tzList, ", ")

	dateStr := day.Format("2006-01-02")
	hogQL := fmt.Sprintf(
		`SELECT properties.$lib AS platform, `+
			`countIf(properties.$lib != 'posthog-android' OR properties.$app_namespace = 'io.mosavi.android') AS overseas, `+
			`countIf(properties.$lib = 'posthog-android' AND properties.$app_namespace != 'io.mosavi.android') AS domestic, `+
			`countIf(properties.$lib = 'posthog-ios' AND properties.$timezone IN (%s)) AS ios_domestic, `+
			`countIf(properties.$lib = 'posthog-ios' AND (properties.$timezone NOT IN (%s) OR properties.$timezone IS NULL)) AS ios_overseas, `+
			`count() AS new_users `+
			`FROM events `+
			`WHERE event = 'app_signup' `+
			`AND toDate(timestamp) = '%s' `+
			`AND ((properties.$lib = 'posthog-ios' AND toString(properties.success) = 'true') `+
			`OR (properties.$lib = 'posthog-android' AND properties.success = '1')) `+
			`GROUP BY platform ORDER BY platform`,
		domesticTzIn, domesticTzIn, dateStr,
	)

	reqBody := postHogQueryRequest{
		Query: postHogQuery{
			Kind:  "HogQLQuery",
			Query: hogQL,
		},
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return 0, 0, 0, 0, 0, 0, fmt.Errorf("marshal posthog request: %w", err)
	}

	reqURL := fmt.Sprintf("%s/api/projects/%s/query/", strings.TrimRight(cfg.BaseURL, "/"), cfg.ProjectID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, reqURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return 0, 0, 0, 0, 0, 0, fmt.Errorf("create posthog request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.ApiKey)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return 0, 0, 0, 0, 0, 0, fmt.Errorf("posthog request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, 0, 0, 0, 0, 0, fmt.Errorf("posthog http status %d", resp.StatusCode)
	}

	var result postHogQueryResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return 0, 0, 0, 0, 0, 0, fmt.Errorf("decode posthog response: %w", err)
	}

	for _, row := range result.Results {
		if len(row) < 6 {
			continue
		}
		var platform string
		var overseas, domestic, iosDom, iosOvs, count int
		if err := json.Unmarshal(row[0], &platform); err != nil {
			continue
		}
		if err := json.Unmarshal(row[1], &overseas); err != nil {
			continue
		}
		if err := json.Unmarshal(row[2], &domestic); err != nil {
			continue
		}
		if err := json.Unmarshal(row[3], &iosDom); err != nil {
			continue
		}
		if err := json.Unmarshal(row[4], &iosOvs); err != nil {
			continue
		}
		if err := json.Unmarshal(row[5], &count); err != nil {
			continue
		}
		switch platform {
		case "posthog-ios":
			iosCount += count
			iosDomestic += iosDom
			iosOverseas += iosOvs
		case "posthog-android":
			androidCount += count
			androidOverseas += overseas
			androidDomestic += domestic
		}
	}

	return
}
