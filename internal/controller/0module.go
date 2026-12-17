package controller

import "go.uber.org/fx"

func Module() fx.Option {
	return fx.Module("controller",
		fx.Invoke(
			RegisterHealth,
			RegisterTranslateProcess,
			RegisterGroupChatController,
			RegisterFeedback,
			RegisterSubmitSpamReport,
			RegisterVersionUpdate,
			RegisterDisappearingMessage,
			RegisterChatEphemeralConfig,
			RegisterUserAccountDeactivate,
			RegisterRelayUserStats,
			RegisterDiscover,
			RegisterApkVerify,
			RegisterUserProfile,
			RegisterUserProfileInternal,
			RegisterPreference,            //
			RegisterChannelProxy,          // thin proxy to the channel service
			RegisterChatInbox,             //
			RegisterChatMessage,           //
			RegisterEventDeletionInternal, //
			RegisterQrcode,                //
		),
	)
}
