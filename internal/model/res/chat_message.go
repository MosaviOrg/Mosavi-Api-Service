package res

// ChatEventsResponse response of message sync / chat history query.
// events are in ascending created_at order; nextSince is the cursor for continued pulling (13-digit milliseconds); hasMore means whether there are more in that direction.
// The event payload reuses ChatInboxEvent.
type ChatEventsResponse struct {
	Events    []ChatInboxEvent `json:"events"`
	NextSince int64            `json:"nextSince"`
	HasMore   bool             `json:"hasMore"`
}
