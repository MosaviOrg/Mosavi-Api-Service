package res

// MessageStatusResult represents a unified structure for both status and open results
type MessageStatusResult struct {
	ID     string `json:"id"`
	State  string `json:"state"`            // unread | read | expired
	BurnAt *int64 `json:"burnAt,omitempty"` // omitted if unread or expired
}

// GetDisappearingMessageStatusResponse represents the response for status query
type GetDisappearingMessageStatusResponse struct {
	Results []MessageStatusResult `json:"results"`
}

// UpdateDisappearingMessageStatusResponse represents the response for open/update request
type UpdateDisappearingMessageStatusResponse struct {
	Results []MessageStatusResult `json:"results"`
}

// Constants for message states
const (
	StateUnread  = "unread"
	StateRead    = "read"
	StateExpired = "expired"
)
