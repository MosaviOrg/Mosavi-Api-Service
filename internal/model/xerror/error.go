package xerror

import (
	"errors"
	"fmt"
)

type Error struct {
	Code int
	Msg  string
}

func (err *Error) Error() string {
	return fmt.Sprintf("code: %d, message: %s", err.Code, err.Msg)
}

func New(msg string, code int) *Error {
	return &Error{
		Code: code,
		Msg:  msg,
	}
}

var (
	Success                        = &Error{Code: 200, Msg: "success"}
	InternalServerError            = &Error{Code: 4600, Msg: "internal server error"}
	RequestParamsFormatError       = &Error{Code: 4601, Msg: "request params format error"}
	RequestParamsValidateError     = &Error{Code: 4602, Msg: "request params validate error"}
	InvalidRequestUrlError         = &Error{Code: 4603, Msg: "filePath is required in the query url"}
	InvalidRequestHeaderError      = &Error{Code: 4604, Msg: "pubkey is required in headers"}
	InvalidRequestUploadIdError    = &Error{Code: 4605, Msg: "uploadId is required in headers"}
	InvalidRequestTotalChunksError = &Error{Code: 4606, Msg: "total chunks is illegal or required in params"}
	AccessTokenValidateError       = &Error{Code: 4607, Msg: "access token validate error"}
	HealthCheckDbFailure           = &Error{Code: 4608, Msg: "health failed, connect postgres DB failed"}
	HealthCheckRedisFailure        = &Error{Code: 4609, Msg: "health failed, connect REDIS failed"}

	MultipartFormReqJsonDataError  = &Error{Code: 4610, Msg: "JSON data field is empty or missing in the request"}
	MultipartFormReqJsonParseError = &Error{Code: 4611, Msg: "Failed to parse JSON data, please ensure the JSON format is correct"}
	MultipartFormReqFileError      = &Error{Code: 4612, Msg: "Failed to retrieve the file from the request, please ensure the file is included and the field name is correct"}

	FileHashQueryFailure       = &Error{Code: 4621, Msg: "Failed to query file hash"}
	FileConversionFailure      = &Error{Code: 4622, Msg: "Error converting file"}
	LinkShareGenerationFailure = &Error{Code: 4623, Msg: "Failed to generate shareable link"}
	FileInfoInsertionFailure   = &Error{Code: 4624, Msg: "Failed to insert file information into the database"}
	UserInfoUpsertFailure      = &Error{Code: 4625, Msg: "Failed to upsert user information"}
	FileSizeCalculationFailure = &Error{Code: 4626, Msg: "Failed to calculate file size"}
	UploadFileOpenFailure      = &Error{Code: 4627, Msg: "Failed to read upload file"}
	FileStorjUploadFailure     = &Error{Code: 4628, Msg: "Failed to upload file to storage"}
	FileStorjPartUploadFailure = &Error{Code: 4629, Msg: "Failed to upload file to storage by multiple parts upload"}

	GenerateLocalTempFileFailure  = &Error{Code: 4631, Msg: "Failed to generate local temporary file"}
	GenerateLocalTempChunkFailure = &Error{Code: 4632, Msg: "Failed to generate local temporary chunk"}
	OpenLocalTempChunkFailure     = &Error{Code: 4633, Msg: "Failed to open local temporary chunk"}
	CopyLocalTempChunkFailure     = &Error{Code: 4634, Msg: "Failed to copy local temporary chunk"}
	MergeLocalTempChunksFailure   = &Error{Code: 4635, Msg: "Failed to merge local temporary chunks"}
	TranscodeVideoFailure         = &Error{Code: 4636, Msg: "Video transcoding failed"}
	CalculateFileHashFailure      = &Error{Code: 4637, Msg: "Failed to calculate file hash"}
	ConvertImageFileFailure       = &Error{Code: 4638, Msg: "Failed to convert image file format"}
	QueryLocalFileChunksFailure   = &Error{Code: 4639, Msg: "Failed to query local stored file chunks"}

	UploadFileChunkFailure            = &Error{Code: 4641, Msg: "Failed to upload chunk by streams upload"}
	SetFileChunkUploadInfoFailure     = &Error{Code: 4642, Msg: "Failed to set ETags to redis"}
	GetUploadedChunksInfoFailure      = &Error{Code: 4643, Msg: "Failed to query ETags from redis"}
	CompleteStorjS3ChunkUploadFailure = &Error{Code: 4644, Msg: "Failed to commit complete info to storj"}
	StreamsUploadProjectInit          = &Error{Code: 4645, Msg: "Failed to init multiple parts upload project"}
	ErrorFileSizeExceedsLimit         = &Error{Code: 4646, Msg: "File size exceeds the limit"}

	UserFileSourceExpired          = &Error{Code: 4651, Msg: "User file source expired"}
	QueryUserInfoByFilePathFailure = &Error{Code: 4652, Msg: "User's required source not found"}
	QueryUserInfoByFileHashFailure = &Error{Code: 4653, Msg: "User's required source not found"}
	ReadChunkToBytesFailure        = &Error{Code: 4654, Msg: "Failed to read chunk to bytes"}
	GetUploadIdFailure             = &Error{Code: 4655, Msg: "Failed to get upload id after trys"}

	ChunkIndexesNotFound = &Error{Code: 4620, Msg: "Didn't find any indexes"}

	GroupApprovalRequiredError  = &Error{Code: -11, Msg: "Group requires approval for new members"}
	OtherJoinGroupError         = &Error{Code: -15, Msg: "An unknown error occurred while joining the group"}
	JoinGroupTimeError          = &Error{Code: -12, Msg: "Time to join the group is expired"}
	JoinGroupIsNotMemberError   = &Error{Code: -15, Msg: "The share user is not a member of the group"}
	JoinGroupSigVerifyError     = &Error{Code: -15, Msg: "Failed to verify the signature"}
	JoinGroupGetKeyError        = &Error{Code: -15, Msg: "Failed to get the latest session key"}
	JoinGroupGetMemberError     = &Error{Code: -15, Msg: "Failed to get the member of the group"}
	JoinGroupGetApprovalError   = &Error{Code: -15, Msg: "Failed to get the approval status"}
	JoinGroupMemberLimitError   = &Error{Code: -14, Msg: "Group member limit reached"}
	LeaveGroupOwnerError        = &Error{Code: -15, Msg: "Group owner cannot leave the group"}
	LeaveGroupLatestFieldError  = &Error{Code: -15, Msg: "Failed to update the latest field for the member"}
	BotPublicKeyNotFound        = &Error{Code: 4701, Msg: "Bot public key not found"}
	NoGroupsFoundForUser        = &Error{Code: 4702, Msg: "No groups found for the user"}
	NoSessionKeysFound          = &Error{Code: 4703, Msg: "No session keys found for the group"}
	QuerySessionKeysFailure     = &Error{Code: 4703, Msg: "Failed to query session keys"}
	QueryGroupMembershipFailure = &Error{Code: 4704, Msg: "Failed to query group membership information"}
	QueryAdminKeysFailure       = &Error{Code: 4705, Msg: "Failed to query admin private keys"}
	NoAdminKeysFound            = &Error{Code: 4706, Msg: "No admin private keys found"}
	NoMembersFound              = &Error{Code: 4707, Msg: "No members found for the group"}
	NoGenPubkeyFoundForGroup    = &Error{Code: 4708, Msg: "No generated public key found for the group"}
	InvalidGroupIDError         = &Error{Code: 4001, Msg: "Invalid or missing group ID"}

	// JoinGroupPubkeyMismatchError: the pubkey query parameter differs from the Pubkey header the gateway verified (joining on behalf of someone else is not allowed)
	JoinGroupPubkeyMismatchError = &Error{Code: -15, Msg: "pubkey does not match the signed Pubkey header"}
	// JoinGroupRateLimitError: one pubkey tried to join too many distinct groups within an hour
	JoinGroupRateLimitError = &Error{Code: -16, Msg: "Too many group join attempts, please try again later"}
	// GroupQueryForbidden: the caller is neither the user themselves / a member of the group nor a trusted backend service
	GroupQueryForbidden = &Error{Code: 4709, Msg: "caller is not allowed to query this group information"}

	FeedbackSaveFailure         = &Error{Code: 4801, Msg: "Feedback save failure"}
	InvalidFeedbackContentError = &Error{Code: 4802, Msg: "Content is required"}
	FeedbackIsLimited           = &Error{Code: 4803, Msg: "Feedback is limited"}
	FeedbackQueryFailure        = &Error{Code: 4804, Msg: "Feedback limit query failure"}

	SubmitSpamReportSaveFailure = &Error{Code: 4901, Msg: "SubmitSpamReport save failure"}

	SlackNotFoundChannel = &Error{Code: 4910, Msg: "Slack Not Found Channel"}

	// Disappearing Message Errors (5000-5010)
	DisMsgTooManyEvents = &Error{Code: 5001, Msg: "too many events in request (max 100)"}
	DisMsgInvalidBurnAt = &Error{Code: 5002, Msg: "invalid burn_at timestamp"}

	// Authorization for reading / writing the disappearing-message configuration
	EphemeralPeerPubkeyRequired = &Error{Code: 5003, Msg: "peerPubkey (64 hex) is required for dm ephemeral config"}
	EphemeralChatForbidden      = &Error{Code: 5004, Msg: "caller is not a participant of the chat"}
	EphemeralGroupManagedByGS   = &Error{Code: 5005, Msg: "group ephemeral config is managed by group service"}
	// EphemeralConfigNotFound: the conversation has no configuration, or the caller may not read it (one answer for both)
	EphemeralConfigNotFound = &Error{Code: 5006, Msg: "ephemeral config not found"}

	WalletAlreadyTerminated = &Error{Code: 5143, Msg: "[terminate wallet] user wallet already terminated"} // wallet already terminated

	// User Account Deactivate Errors (5900-5910)
	UserAlreadyDeleted    = &Error{Code: 5903, Msg: "[user] user already deleted"}
	DeleteUserFailed      = &Error{Code: 5904, Msg: "[user] deleted user failed"}
	DeactivateWalletFirst = &Error{Code: 5905, Msg: "[user] Please deactivate wallet before deactivating user account"}

	// Relay User Stats (6100-6110)
	RelayUserStatQueryFailure       = &Error{Code: 6101, Msg: "Failed to query relay user stats"}
	RelayUserCountQueryFailure      = &Error{Code: 6102, Msg: "Failed to query relay user count from relays"}
	RelayUserStatUpsertFailure      = &Error{Code: 6103, Msg: "Failed to upsert relay user stats"}
	RelayUserStatSourceFetchFailure = &Error{Code: 6104, Msg: "Failed to fetch new user counts from external sources"}

	// Encryption (6400-6410)
	DecryptRequestFailed = &Error{Code: 6409, Msg: "Failed to decrypt request"}

	// APK Verify (6500-6510)
	ApkQueryFailure         = &Error{Code: 6502, Msg: "apk query failure"}
	ApkMetaParseFailure     = &Error{Code: 6503, Msg: "apk meta parse failure"}
	ApkRecordNotFound       = &Error{Code: 6505, Msg: "apk record not found"}
	QRCodeSchemeUnsupported = &Error{Code: 6506, Msg: "qrcode scheme unsupported"} // QR code scheme unrecognized / not supported yet

	// User Profile (6600-6610) - user profile domain
	UserProfileQueryFailure        = &Error{Code: 6601, Msg: "Failed to query user profiles"}                 // bulk query by public key
	UserProfilePubkeyMismatch      = &Error{Code: 6602, Msg: "metadata pubkey mismatch or signature invalid"} // business error
	UserProfileUpsertFailure       = &Error{Code: 6603, Msg: "Failed to upsert user profile"}                 // database error
	UserProfileRelayPublishFailure = &Error{Code: 6604, Msg: "Failed to publish profile event to relays"}     // relay publish error
	UserProfileAlreadyExists       = &Error{Code: 6605, Msg: "user profile already exists"}                   // business error

	// User Preferences (6611-6620) - user preference domain
	UserPreferenceQueryFailure  = &Error{Code: 6611, Msg: "Failed to query user preferences"}  // database error (GET /api/v1/me/preferences)
	UserPreferenceUpsertFailure = &Error{Code: 6612, Msg: "Failed to upsert user preferences"} // database error (PUT /api/v1/me/preferences)

	// Channel front proxy (6621-6630) - thin proxy to the channel service
	ChannelUpstreamError    = &Error{Code: 6621, Msg: "channel internal service unavailable"} // channel service unreachable / timeout / failure
	LinkCodePrefixInvalid   = &Error{Code: 6622, Msg: "invalid linkCode prefix"}              // validation: prefix is not ch_/gr_ (GET /api/v1/links/preview)
	GroupPreviewUnsupported = &Error{Code: 6623, Msg: "group preview not supported yet"}      // gr_ group preview is not supported yet (GET /api/v1/links/preview)

	// Channel message aggregation / Inbox (6700-6710) - channel domain
	ChannelInboxMemberQueryFailure = &Error{Code: 6701, Msg: "Failed to query joined channels"}                    // membership check query failed
	ChannelInboxEventQueryFailure  = &Error{Code: 6702, Msg: "Failed to query channel messages"}                   // channel message query failed
	ChannelInboxSessionExpired     = &Error{Code: 6703, Msg: "inbox session expired, please retry with full body"} // requestId session invalid

	// Clear messages along with a block (6711-6713) - channel domain / POST /internal/v1/events/deletions
	EventDeletionQueryFailure        = &Error{Code: 6711, Msg: "Failed to query deletable events"}  // query the event ids to delete
	EventDeletionRelayPublishFailure = &Error{Code: 6712, Msg: "Failed to publish kind5 to relays"} // kind5 publish failed
	EventDeletionDeleteFailure       = &Error{Code: 6713, Msg: "Failed to delete events"}           // delete events from the database
)

// causedError is a coded error that also carries the cause. The client sees only the code and message of the coded
// error (Error and response.Error are unchanged); the cause and the class are for the single log line written by the
// top-level handler.
type causedError struct {
	coded *Error
	cause error
	class Class
}

// Class rates an error for logging where the code alone cannot: some codes are returned both for a client mistake and
// for a server fault (for example DeleteUserFailed).
type Class int

const (
	// ClassByCode: the logging helper decides from the code (default).
	ClassByCode Class = iota
	// ClassClient: a client mistake or an expected outcome; logged at DEBUG.
	ClassClient
	// ClassRefused: refused by a business rule; logged at INFO.
	ClassRefused
	// ClassSuspicious: a refusal worth noticing when it repeats (bad signature, pubkey mismatch); rate-limited WARN.
	ClassSuspicious
)

func (e *causedError) Error() string { return e.coded.Error() }

// Unwrap returns the coded error first, so errors.As / errors.Is find the code before anything inside the cause.
func (e *causedError) Unwrap() []error { return []error{e.coded, e.cause} }

// WithCause returns coded with cause attached for logging. A nil cause returns coded itself.
func WithCause(coded *Error, cause error) error {
	if cause == nil {
		return coded
	}
	return &causedError{coded: coded, cause: cause}
}

// WithClass returns coded with a logging class and a reason attached. The client still sees only coded.
func WithClass(coded *Error, class Class, reason error) error {
	return &causedError{coded: coded, cause: reason, class: class}
}

// ClassOf returns the class attached with WithClass, or ClassByCode.
func ClassOf(err error) Class {
	var ce *causedError
	if errors.As(err, &ce) {
		return ce.class
	}
	return ClassByCode
}

// CauseOf returns the cause attached with WithCause / WithClass, or nil.
func CauseOf(err error) error {
	var ce *causedError
	if errors.As(err, &ce) {
		return ce.cause
	}
	return nil
}
