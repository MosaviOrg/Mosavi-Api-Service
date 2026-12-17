package service

import "go.uber.org/fx"

func Module() fx.Option {
	return fx.Module("service", fx.Provide(
		NewHealth,
		NewTranslateProcessService,
		NewGetGroupBotInfoService,
		NewGetSessionKeysService,
		NewGetUserGroupIDsService,
		NewGetGroupMembersService,
		NewQRCodeJoinGroupService,
		NewAdminKeyService,
		NewFeedbackService,
		NewSubmitSpamReportService,
		NewDisappearingMessageService,
		NewChatEphemeralConfigService,
		NewUserAccountDeactivateService,
		NewRelayUserStatsService,
		NewGatewayStatsRetentionService, // gateway statistics table retention
		NewDiscoverService,
		NewApkVerifyService,
		NewUserProfileBackfillService, //
		NewUserProfileService,         //
		NewUserProfileInternalService, //
		NewPreferenceService,          //
		NewChannelProxyService,        // thin proxy to the channel service
		NewChatInboxService,           //
		NewChatMessageService,         //
		NewEventDeletionService,       //
		NewQrcodeService,              //
		NewCron,                       // cron job aggregation
	))
}
