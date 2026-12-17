// Package constants centralizes constants to avoid scattered literals.
package constants

// Job name constants of the cron mode (cmd/cron).
// To add a job: add a case to the runJob switch in cmd/cron/app.go and add a constant here.
const (
	JobUserProfileBackfill = "user_profile_backfill" // backfill kind=0 user profiles into mosavi_user
)

// Log prefix, to distinguish cron-mode output.
const (
	LogPrefixCron = "[cron]"
)
