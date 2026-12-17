package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// DailyUserMetric holds the schema definition for daily user metrics.
type DailyUserMetric struct {
	ent.Schema
}

// Fields of the DailyUserMetric.
func (DailyUserMetric) Fields() []ent.Field {
	return []ent.Field{
		field.Time("day").
			Immutable().
			Comment("Statistics date (day-level, JST)"),

		// All platforms
		field.Int("total_users_app").
			NonNegative().
			Optional(),
		field.Int("new_users_app").
			NonNegative().
			Optional(),
		field.Int("dau_app").
			NonNegative().
			Optional(),

		// iOS
		field.Int("total_users_ios").
			NonNegative().
			Optional(),
		field.Int("new_users_ios").
			NonNegative().
			Optional(),
		field.Int("dau_ios").
			NonNegative().
			Optional(),

		// Android
		field.Int("total_users_android").
			NonNegative().
			Optional(),
		field.Int("new_users_android").
			NonNegative().
			Optional(),
		field.Int("dau_android").
			NonNegative().
			Optional(),

		// DAU split between mainland China / overseas (decided by user_agent.TimeZoneID + app_name)
		// All platforms total
		field.Int("dau_domestic").
			NonNegative().
			Optional(),
		field.Int("dau_overseas").
			NonNegative().
			Optional(),
		// iOS
		field.Int("dau_ios_domestic").
			NonNegative().
			Optional(),
		field.Int("dau_ios_overseas").
			NonNegative().
			Optional(),
		// Android
		field.Int("dau_android_domestic").
			NonNegative().
			Optional(),
		field.Int("dau_android_overseas").
			NonNegative().
			Optional(),
		// Android mainland split further: cn_apk = mainland installation package (app_name!=Mosavi), gp_cn = Google Play with a mainland time zone
		field.Int("dau_android_cn_apk").
			NonNegative().
			Optional(),
		field.Int("dau_android_gp_cn").
			NonNegative().
			Optional(),

		// Countly raw data (<1.8.0)
		field.Int("countly_new_users_ios_before_1_8").
			NonNegative().
			Optional(),
		field.Int("countly_new_users_android_before_1_8").
			NonNegative().
			Optional(),

		// Countly raw data (>=1.8.0)
		field.Int("countly_new_users_ios_since_1_8").
			NonNegative().
			Optional(),
		field.Int("countly_new_users_android_since_1_8").
			NonNegative().
			Optional(),

		// PostHog raw data (>=1.8.0)
		field.Int("posthog_new_users_ios").
			NonNegative().
			Optional(),
		field.Int("posthog_new_users_android").
			NonNegative().
			Optional(),
		// Android split by $app_namespace: io.mosavi.android is overseas, the rest is domestic
		field.Int("posthog_new_users_android_overseas").
			NonNegative().
			Optional(),
		field.Int("posthog_new_users_android_domestic").
			NonNegative().
			Optional(),
		// iOS split by the $timezone of the app_signup event:
		// mainland = Asia/Chongqing / Asia/Shanghai / Asia/Urumqi, the rest is overseas
		field.Int("posthog_new_users_ios_domestic").
			NonNegative().
			Optional(),
		field.Int("posthog_new_users_ios_overseas").
			NonNegative().
			Optional(),

		field.String("source_note").
			Optional().
			Comment("Description of data sources used for this day"),

		field.Int64("generated_at").
			DefaultFunc(func() int64 { return time.Now().Unix() }).
			Immutable().
			Comment("Time when this record was generated (unix seconds)"),
	}
}

// Indexes of the DailyUserMetric.
func (DailyUserMetric) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("day").Unique(),
	}
}
