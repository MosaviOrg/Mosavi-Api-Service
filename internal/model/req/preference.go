package req

// UpdateMyPreferencesParams request body for updating my preferences.
//
// Phase 1 has only requireApproval; *bool + binding/validate required distinguishes "not sent (nil) -> 4601"
// from "explicitly sent false -> passes". For a pointer, required only checks non-nil and does not dereference to check the zero value.
type UpdateMyPreferencesParams struct {
	RequireApproval *bool `json:"requireApproval" binding:"required" validate:"required"`
}
