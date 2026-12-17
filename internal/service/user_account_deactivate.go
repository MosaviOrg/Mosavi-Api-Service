package service

import (
	"fmt"
	"strings"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/logmask"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/constant"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/nostr_ext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/web"
	"github.com/nbd-wtf/go-nostr"
)

// UserAccountDeactivateService provides methods to get user group IDs
type UserAccountDeactivateService struct {
	Config      config.Env
	RedisClient *infra.Redis
}

// NewUserAccountDeactivateService creates a new instance of UserAccountDeactivateService
func NewUserAccountDeactivateService(
	config config.Env,
	redisClient *infra.Redis,
) *UserAccountDeactivateService {
	return &UserAccountDeactivateService{
		Config:      config,
		RedisClient: redisClient,
	}
}

// Save to repo
func (s *UserAccountDeactivateService) UserAccountDeactivate(
	ctx *apicontext.ApiContext,
	params req.PostUserAccountDeactivateParams,
	headers map[string]string,
) error {
	ctx.Trace()
	logger := log.WithTraceIds(ctx.GetTraceId(), ctx.GetRootTraceId())
	logger.Debugf("[UserAccountDeactivate] start processing user account deactivation")

	event := params.Event
	var err error
	// 1. Build the nostr event
	nostrEvent, err := nostr_ext.BuildUserAccountDeactivateEvent(ctx, s.Config, event)
	if err != nil {
		return xerror.WithCause(xerror.DeleteUserFailed, fmt.Errorf("[UserAccountDeactivate] build deactivate event: %w", err))
	}

	// 1.1 Verify the signature (a client error, still answered with DeleteUserFailed as before)
	checkSignature, err := nostrEvent.CheckSignature()
	if !checkSignature || err != nil {
		return xerror.WithClass(xerror.DeleteUserFailed, xerror.ClassSuspicious,
			fmt.Errorf("[UserAccountDeactivate] event signature verification failed, event=%s: %v", nostrEvent.ID, err))
	}

	// 1.2 Verify that the event public key matches the requester (the Pubkey header after the gateway verified the signature):
	// only the requester's own account may be deactivated, and the later wallet status is queried by the requester, so the two must be the same person.
	requesterPubkey := headers["pubkey"]
	if !isSamePubkey(requesterPubkey, nostrEvent.PubKey) {
		return xerror.WithClass(xerror.DeleteUserFailed, xerror.ClassSuspicious,
			fmt.Errorf("[UserAccountDeactivate] event pubkey does not match requester: requester=%s event=%s",
				logmask.Pubkey(requesterPubkey), logmask.Pubkey(nostrEvent.PubKey)))
	}

	// 2. Query whether the relay has already sent it
	eventID := nostrEvent.GetID()

	queryResults, err := nostr_ext.QueryEventOnRelays(ctx, s.Config, eventID)
	if err != nil {
		return xerror.WithCause(xerror.InternalServerError, fmt.Errorf("[UserAccountDeactivate] query event on relays: %w", err))
	}
	if len(queryResults) > 0 {
		return xerror.WithCause(xerror.UserAlreadyDeleted, fmt.Errorf("deactivate event %s already on the relays", eventID))
	}

	getWalletAgreementUrl := fmt.Sprintf(s.Config.Wallet.WalletBaseUrl, constant.APIPathWalletAgreement)
	logger.Debugf("[UserAccountDeactivate] checking wallet agreement")
	// 1.wallet api
	walletAgreementResponse, err :=
		web.GetAPI[res.GetWalletAgreementResponse](
			getWalletAgreementUrl,
			headers,
		)
	if err != nil {
		return xerror.WithCause(xerror.DeleteUserFailed, fmt.Errorf("[UserAccountDeactivate] get wallet agreement: %w", err))
	}

	logger.Debugf("[UserAccountDeactivate] wallet status: %s", walletAgreementResponse.Data.WalletStatus)
	// The wallet is unregistered or already terminated, so deactivating the account is allowed
	if walletAgreementResponse.Code == xerror.WalletAlreadyTerminated.Code ||
		(walletAgreementResponse.Code == 0 && walletAgreementResponse.Data.WalletStatus == constant.UserStatusInactive) {
		logger.Debugf("[UserAccountDeactivate] wallet already terminated, proceeding with account deactivation")
	} else {
		// If the user has not terminated the wallet, deactivating the account is not allowed
		if walletAgreementResponse.Data.WalletStatus == "" {
			return xerror.WithCause(xerror.DeleteUserFailed,
				fmt.Errorf("[UserAccountDeactivate] wallet agreement answer has an empty wallet status, code=%d", walletAgreementResponse.Code))
		}
		// 1.1 Determine whether the wallet is active
		if walletAgreementResponse.Data.WalletStatus == constant.UserStatusActive {
			return xerror.DeactivateWalletFirst
		}
		return xerror.WithCause(xerror.DeleteUserFailed,
			fmt.Errorf("[UserAccountDeactivate] unexpected wallet status %q, code=%d", walletAgreementResponse.Data.WalletStatus, walletAgreementResponse.Code))
	}

	// 2. Build and send the nostr event
	logger.Debugf("[UserAccountDeactivate] built event with ID: %s", eventID)

	var events []nostr.Event
	events = append(events, *nostrEvent)
	logger.Debugf("[UserAccountDeactivate] sending event to relays...")
	results, err := nostr_ext.SendEventToRelays(ctx, s.Config, events)
	for _, relayResult := range results {
		if relayResult.Error != nil {
			return xerror.WithCause(xerror.DeleteUserFailed,
				fmt.Errorf("[UserAccountDeactivate] send event %s to relay %s: %w", eventID, log.Scrub(relayResult.RelayURL), relayResult.Error))
		} else {
			logger.Debugf("[UserAccountDeactivate] sent event to relay: %s", log.Scrub(relayResult.RelayURL))
		}
	}

	logger.Debugf("[UserAccountDeactivate] user account deactivation completed successfully")
	return nil
}

// isSamePubkey compares whether two hex public keys are the same (ignoring leading/trailing whitespace and case); if either is empty they are treated as different.
func isSamePubkey(a, b string) bool {
	a = strings.ToLower(strings.TrimSpace(a))
	b = strings.ToLower(strings.TrimSpace(b))
	return a != "" && a == b
}
