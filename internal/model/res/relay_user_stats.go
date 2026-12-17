package res

type RelayUserStatsResponse struct {
	BaseDate                        string                     `json:"base_date"`
	TotalUsers                      int                        `json:"total_users"`
	NewUsers                        int                        `json:"new_users"`
	DailyActiveUsers                int                        `json:"daily_active_users"`
	TotalUsersIOS                   int                        `json:"total_users_ios"`
	NewUsersIOS                     int                        `json:"new_users_ios"`
	DailyActiveUsersIOS             int                        `json:"daily_active_users_ios"`
	TotalUsersAndroid               int                        `json:"total_users_android"`
	NewUsersAndroid                 int                        `json:"new_users_android"`
	DailyActiveUsersAndroid         int                        `json:"daily_active_users_android"`
	ComparisonData                  []RelayUserStatsComparison `json:"comparison_data,omitempty"`
	WeeklyActiveUsers               []WeeklyActiveUsersItem    `json:"weekly_active_users,omitempty"`
	MonthlyActiveUsers              []MonthlyActiveUsersItem   `json:"monthly_active_users,omitempty"`
	CountlyNewUsersIOSBefore1_8     int                        `json:"countly_new_users_ios_before_1_8"`
	CountlyNewUsersAndroidBefore1_8 int                        `json:"countly_new_users_android_before_1_8"`
	CountlyNewUsersIOSSince1_8      int                        `json:"countly_new_users_ios_since_1_8"`
	CountlyNewUsersAndroidSince1_8  int                        `json:"countly_new_users_android_since_1_8"`
	PostHogNewUsersIOS              int                        `json:"posthog_new_users_ios"`
	PostHogNewUsersAndroid          int                        `json:"posthog_new_users_android"`
	PostHogNewUsersAndroidOverseas  int                        `json:"posthog_new_users_android_overseas"`
	PostHogNewUsersAndroidDomestic  int                        `json:"posthog_new_users_android_domestic"`
	PostHogNewUsersIOSDomestic      int                        `json:"posthog_new_users_ios_domestic"`
	PostHogNewUsersIOSOverseas      int                        `json:"posthog_new_users_ios_overseas"`
	DauDomestic                     int                        `json:"dau_domestic"`
	DauOverseas                     int                        `json:"dau_overseas"`
	DauIOSDomestic                  int                        `json:"dau_ios_domestic"`
	DauIOSOverseas                  int                        `json:"dau_ios_overseas"`
	DauAndroidDomestic              int                        `json:"dau_android_domestic"`
	DauAndroidOverseas              int                        `json:"dau_android_overseas"`
	DauAndroidCNAPK                 int                        `json:"dau_android_cn_apk"`
	DauAndroidGPCN                  int                        `json:"dau_android_gp_cn"`
}

type RelayUserStatsComparison struct {
	Date                    string `json:"date"`
	DailyActiveUsersIOS     int    `json:"daily_active_users_ios"`
	DailyActiveUsersAndroid int    `json:"daily_active_users_android"`
	DailyActiveUsers        int    `json:"daily_active_users"`
	NewUsers                int    `json:"new_users"`
}

type WeeklyActiveUsersItem struct {
	WeekStart  string `json:"week_start"`
	WeekEnd    string `json:"week_end"`
	WAU        int    `json:"wau"`
	WAUIOS     int    `json:"wau_ios"`
	WAUAndroid int    `json:"wau_android"`
}

type MonthlyActiveUsersItem struct {
	Month      string `json:"month"`
	MAU        int    `json:"mau"`
	MAUIOS     int    `json:"mau_ios"`
	MAUAndroid int    `json:"mau_android"`
}
