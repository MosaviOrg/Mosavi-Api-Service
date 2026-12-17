package res

// DeleteMemberEventsResponse is the response of deleting member events by filter.
//
// DeletedCount is the number of events to delete (= length of EventIds, i.e. the total number of ids carried by the kind5 that is sent);
// deletion is delegated to the Relay via kind5; with no match it is 0 and EventIds is an empty array.
type DeleteMemberEventsResponse struct {
	DeletedCount int      `json:"deletedCount"`
	EventIds     []string `json:"eventIds"`
}
