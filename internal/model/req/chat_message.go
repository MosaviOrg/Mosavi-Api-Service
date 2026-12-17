package req

// EventsSyncParams query parameters of the message sync endpoint.
// since is 13-digit milliseconds (0 on first sync, equivalent to starting from the join time); omitted / 0 is treated as the first sync.
type EventsSyncParams struct {
	Since int64 `form:"since" validate:"min=0"`
}

// ChannelMessagesParams query parameters of the chat history message query.
type ChannelMessagesParams struct {
	// Since 13-digit milliseconds, the base time of the query
	Since int64 `form:"since" validate:"min=0"`
	// ChatID channel ID (required, single-channel query)
	ChatID string `form:"chatId" validate:"required"`
	// Direction before (older) / after (newer)
	Direction string `form:"direction" validate:"oneof=before after"`
	// PageSize items per page, 1..200
	PageSize int `form:"pageSize" validate:"min=1,max=200"`
}
