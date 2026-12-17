package res

// MyPreferences combined user preference data (response data).
//
// Phase 1 has only requireApproval; with no preference row it returns false according to the column DEFAULT FALSE (GET has no side effects and does not create a row).
type MyPreferences struct {
	RequireApproval bool `json:"requireApproval"`
}
