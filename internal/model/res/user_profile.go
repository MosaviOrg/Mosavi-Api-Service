package res

// GetUserProfileResponse is the user profile query response and is also reused as the JSON structure cached in Redis.
// A subset of the business fields (without raw_content).
type GetUserProfileResponse struct {
	Pubkey    string `json:"pubkey"`
	Name      string `json:"name"`
	Avatar    string `json:"avatar"`
	About     string `json:"about"`
	Nip05     string `json:"nip05"`
	Lud16     string `json:"lud16"`
	Gender    string `json:"gender"`
	Location  string `json:"location"`
	Deleted   *bool  `json:"deleted"`
	CreatedAt int64  `json:"createdAt"`
}

// GetUserProfilesResponse is the response of querying user profiles in bulk by public key.
// Pubkeys that are not found are omitted from profiles; when none are found, profiles is an empty array.
type GetUserProfilesResponse struct {
	Profiles []*GetUserProfileResponse `json:"profiles"`
}
