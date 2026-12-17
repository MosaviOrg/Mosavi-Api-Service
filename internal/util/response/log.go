package response

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
)

// LogLevel is the level LogError writes a request error at.
type LogLevel int

const (
	// LevelDebug: a client mistake or an expected outcome (validation, missing header, not found).
	LevelDebug LogLevel = iota
	// LevelInfo: a request refused by a business rule (permission, rate limit, limit reached, state conflict).
	LevelInfo
	// LevelSuspicious: a refusal worth noticing when it repeats (signature or pubkey mismatch, untrusted caller):
	// WARN at most once per minute, otherwise DEBUG.
	LevelSuspicious
	// LevelError: a server-side fault (database, relay, upstream service, internal error).
	LevelError
)

// Client errors by identity. Identity rather than code: some codes are shared by a client error and a server error
// (-15, 4703).
var (
	debugErrors = map[*xerror.Error]bool{
		xerror.RequestParamsFormatError:       true,
		xerror.RequestParamsValidateError:     true,
		xerror.InvalidRequestUrlError:         true,
		xerror.InvalidRequestHeaderError:      true,
		xerror.InvalidRequestUploadIdError:    true,
		xerror.InvalidRequestTotalChunksError: true,
		xerror.AccessTokenValidateError:       true,
		xerror.MultipartFormReqJsonDataError:  true,
		xerror.MultipartFormReqJsonParseError: true,
		xerror.MultipartFormReqFileError:      true,
		xerror.ErrorFileSizeExceedsLimit:      true,
		xerror.UserFileSourceExpired:          true,
		xerror.InvalidGroupIDError:            true,
		xerror.BotPublicKeyNotFound:           true,
		xerror.NoGroupsFoundForUser:           true,
		xerror.NoSessionKeysFound:             true,
		xerror.NoAdminKeysFound:               true,
		xerror.NoMembersFound:                 true,
		xerror.NoGenPubkeyFoundForGroup:       true,
		xerror.GroupApprovalRequiredError:     true,
		xerror.JoinGroupTimeError:             true,
		xerror.InvalidFeedbackContentError:    true,
		xerror.DisMsgTooManyEvents:            true,
		xerror.DisMsgInvalidBurnAt:            true,
		xerror.EphemeralPeerPubkeyRequired:    true,
		xerror.EphemeralConfigNotFound:        true,
		xerror.DecryptRequestFailed:           true,
		xerror.ApkRecordNotFound:              true,
		xerror.QRCodeSchemeUnsupported:        true,
		xerror.LinkCodePrefixInvalid:          true,
		xerror.GroupPreviewUnsupported:        true,
		xerror.ChannelInboxSessionExpired:     true,
	}
	infoErrors = map[*xerror.Error]bool{
		xerror.GroupQueryForbidden:       true,
		xerror.JoinGroupIsNotMemberError: true,
		xerror.JoinGroupMemberLimitError: true,
		xerror.JoinGroupRateLimitError:   true,
		xerror.LeaveGroupOwnerError:      true,
		xerror.FeedbackIsLimited:         true,
		xerror.EphemeralChatForbidden:    true,
		xerror.EphemeralGroupManagedByGS: true,
		xerror.WalletAlreadyTerminated:   true,
		xerror.UserAlreadyDeleted:        true,
		xerror.DeactivateWalletFirst:     true,
		xerror.UserProfileAlreadyExists:  true,
	}
	suspiciousErrors = map[*xerror.Error]bool{
		xerror.JoinGroupSigVerifyError:      true,
		xerror.JoinGroupPubkeyMismatchError: true,
		xerror.UserProfilePubkeyMismatch:    true,
	}
	// codes of errors built at run time with xerror.New (request binding / validation details)
	debugCodes = map[int]bool{
		xerror.RequestParamsFormatError.Code:   true,
		xerror.RequestParamsValidateError.Code: true,
	}
)

// suspiciousLimiter bounds the WARN lines of LevelSuspicious errors across all handlers.
var suspiciousLimiter = log.NewLimiter(time.Minute)

// LogLevelOf returns the level a request error is logged at: client errors DEBUG / INFO, repeated-refusal errors
// LevelSuspicious, a cancelled request DEBUG, every other coded or uncoded error ERROR.
func LogLevelOf(err error) LogLevel {
	if errors.Is(err, context.Canceled) {
		return LevelDebug
	}
	switch xerror.ClassOf(err) {
	case xerror.ClassClient:
		return LevelDebug
	case xerror.ClassRefused:
		return LevelInfo
	case xerror.ClassSuspicious:
		return LevelSuspicious
	}
	var e *xerror.Error
	if !errors.As(err, &e) {
		return LevelError
	}
	switch {
	case debugErrors[e]:
		return LevelDebug
	case infoErrors[e]:
		return LevelInfo
	case suspiciousErrors[e]:
		return LevelSuspicious
	case debugCodes[e.Code]:
		return LevelDebug
	}
	return LevelError
}

// LogError writes one line for a request error at the level of its class (LogLevelOf). The line is the formatted
// message followed by the error and, when the error carries one (xerror.WithCause), the sanitised cause.
// Use it once per request, in the handler that writes the response.
func LogError(l *log.ContextLogger, err error, template string, args ...interface{}) {
	if err == nil {
		return
	}
	if l == nil {
		l = log.WithFields()
	}
	l = l.WithFields(log.CallSite(1))
	msg := fmt.Sprintf(template, args...) + ": " + describe(err)
	switch LogLevelOf(err) {
	case LevelDebug:
		l.Debug(msg)
	case LevelInfo:
		l.Info(msg)
	case LevelSuspicious:
		suspiciousLimiter.Warnf(l, "%s", msg)
	default:
		l.Error(msg)
	}
}

// describe returns the sanitised text of err plus its cause. With a cause, the text of err itself is the coded error
// (its own message, no driver text) and only the cause goes through SafeErr.
func describe(err error) string {
	if cause := xerror.CauseOf(err); cause != nil {
		return err.Error() + ", cause: " + log.SafeErr(cause)
	}
	return log.SafeErr(err)
}
