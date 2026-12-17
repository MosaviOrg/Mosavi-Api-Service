package req

// UpdateMyProfileParams - request body of PUT /v1/me/profile
//
// metadata: the user's kind=0 metadata event (NostrEvent). content is the profile JSON;
//
//	after the supported fields are saved, the original metadata is published to the Relay.
type UpdateMyProfileParams struct {
	Metadata NostrEvent `json:"metadata" binding:"required"`
}

// CreateMyProfileParams - request body of POST /v1/me/profile
//
// Same structure as UpdateMyProfileParams; the difference is in the service layer: it checks that the user does not exist before creating.
type CreateMyProfileParams struct {
	Metadata NostrEvent `json:"metadata" binding:"required"`
}

// GetUserProfilesParams - request body of POST /internal/v1/users/profiles
//
// pubkeys: list of user public keys to query, 64-character HEX. Non-empty, at most 100 per request.
//
//	Internal endpoint, governed by the internal network / gateway; no self-authentication.
type GetUserProfilesParams struct {
	Pubkeys []string `json:"pubkeys" binding:"required,min=1,max=100,dive,len=64,hexadecimal"`
}
