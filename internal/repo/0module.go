package repo

import "go.uber.org/fx"

func Module() fx.Option {
	return fx.Module("repo", fx.Provide(
		NewGroupBotRepo,
		NewAdminKeyRepo,
		NewFeedbackRepo,
		NewSubmitSpamReportRepo,
		NewDisappearingMessageRepo,
		NewChatEphemeralConfigRepo,
		NewDailyUserMetricRepo,
		NewGatewayStatsRetentionRepo, // gateway statistics table retention
		NewDiscoverRepo,
		NewApkVerifyRepo,
		NewUserProfileBackfillRepo, //
		NewUserProfileRepo,         //
		NewUserPreferenceRepo,      //
		NewChatInboxRepo,           //
		NewChatMessageRepo,         //
		NewEventDeletionRepo,       //
	))
}
