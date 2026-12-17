package res

// ChatInboxEvent nostr event payload of relay.event (kind=4001)
type ChatInboxEvent struct {
	ID        string     `json:"id"`
	Pubkey    string     `json:"pubkey"`
	CreatedAt int64      `json:"created_at"`
	Kind      int        `json:"kind"`
	Tags      [][]string `json:"tags"`
	Content   string     `json:"content"`
	Sig       string     `json:"sig"`
}

// ChatInboxItem aggregated result of a single channel.
// unreadCount is the real count over the open interval created_at > lastReadAt (msg_type=1 only, excluding the user's own), with no upper limit;
// eventList is the closed interval created_at >= since/1000 (all msg_type, including the user's own), created_at desc, capped at 100 per channel;
// lastEventAt/lastEventId are taken from eventList[0] (the latest one).
type ChatInboxItem struct {
	ChatID      string           `json:"chatId"`
	UnreadCount int              `json:"unreadCount"`
	LastEventAt int64            `json:"lastEventAt"`
	LastEventID string           `json:"lastEventId"`
	EventList   []ChatInboxEvent `json:"eventList"`
}

// ChatInboxResponse channel inbox response.
// requestId is the session ID of this round (echoed back as is when paging); page/totalPages are the channel page number and total pages;
// hasMore = page < totalPages; nextSince is max(created_at)*1000 of the events in this response (13-digit milliseconds),
// echoes the session since when there are no events; the client takes the global maximum across pages as the since of the next round.
type ChatInboxResponse struct {
	RequestID  string          `json:"requestId"`
	Page       int             `json:"page"`
	TotalPages int             `json:"totalPages"`
	HasMore    bool            `json:"hasMore"`
	NextSince  int64           `json:"nextSince"`
	List       []ChatInboxItem `json:"list"`
}
