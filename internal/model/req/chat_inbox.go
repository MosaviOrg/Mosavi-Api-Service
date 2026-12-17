package req

// ChatInboxChannelParams is the cursor of a single channel (uploaded on the first request).
type ChatInboxChannelParams struct {
	// ChatID local channel ID, corresponding to the p tag value of relay.event
	ChatID string `json:"chatId"`
	// LastReadAt timestamp (seconds) of the last message read in the channel; pass 0 if never read. Used only for unreadCount
	LastReadAt int64 `json:"lastReadAt"`
}

// ChatInboxParams is the request body of the aggregated channel message pull.
//
// Two forms, distinguished by whether RequestID exists:
//   - First request (no RequestID): upload all channels {Since, Channels}
//   - Paging request (with RequestID): carries only {RequestID, Page}
//
// Bound by ShouldBindJSON in the controller; business validation is in the service layer.
type ChatInboxParams struct {
	// Since global lower bound of events, 13-digit milliseconds (the server divides by 1000 to seconds); pass 0 on the first request. Ignored when paging (taken from the session)
	Since int64 `json:"since"`
	// Channels all channel cursors uploaded on the first request (total at most 2000). Ignored when paging.
	// Empty = full-enumeration mode: the server takes all joined channels itself and treats each channel's lastReadAt as 0 (all unread)
	Channels []ChatInboxChannelParams `json:"channels"`
	// RequestID session ID returned by the first response; supplying it enters paging mode
	RequestID string `json:"requestId"`
	// Page channel page number (starting from 1); required when paging. The first request returns page 1 by default
	Page int `json:"page"`
}
