package req

// DeleteMemberEventsParams - request body of POST /internal/v1/events/deletions
//
// Clear messages along with a block: delete the recent channel messages of blocked users by pubkeys + channelId + time window,
// and publish a kind5 deletion event to the Relay. Internal endpoint, governed by the internal network / gateway; no self-authentication.
//
//   - ChannelId:   target channel ID, 64-character HEX; matches the ["p", channelId] tag of the event.
//   - Pubkeys:     list of author public keys (blocked users) of the events to delete, elements are 64-character HEX, non-empty, at most 100.
//   - WindowHours: deletion time window (hours), optional; omitted / 0 means 24, and only createdAt >= now - windowHours is deleted.
type DeleteMemberEventsParams struct {
	ChannelId   string   `json:"channelId" binding:"required,len=64,hexadecimal"`
	Pubkeys     []string `json:"pubkeys" binding:"required,min=1,max=100,dive,len=64,hexadecimal"`
	WindowHours int      `json:"windowHours" binding:"omitempty,min=1,max=168"`
}
