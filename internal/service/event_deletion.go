package service

import (
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/nostr_ext"
	"github.com/nbd-wtf/go-nostr"
)

// Constants of the kind5 deletion event for clearing messages along with a block.
const (
	// kind5DeletionKind is the Nostr deletion event kind (NIP-09). A non-standard variant of broadcast-style channel deletion notices:
	// tags use ["p", channelId] to address the channel and content carries the array of deleted event ids (rather than the standard ["e", id]),
	// signed by the service pubkey (cross-author deletion, accepted because clients trust service_pubkey).
	kind5DeletionKind = 5
	// kind5MaxIDsPerEvent is the upper limit of event ids carried in the content of one kind5; beyond it the ids are split into several events.
	kind5MaxIDsPerEvent = 500
	// defaultWindowHours is the default deletion time window (hours).
	defaultWindowHours = 24
)

// EventDeletionService implements clearing messages along with a block:
// it queries the event ids of the channel messages to delete by pubkeys + channelId + time window, builds a kind5 deletion event and publishes it to the Relay.
//
// Deletion is delegated to the Relay via kind5 (NIP-09 model); this service does not delete relay.event directly.
type EventDeletionService struct {
	repo   *repo.EventDeletionRepo
	config config.Env
}

func NewEventDeletionService(r *repo.EventDeletionRepo, cfg config.Env) *EventDeletionService {
	return &EventDeletionService{repo: r, config: cfg}
}

// DeleteMemberEvents queries the event ids to delete -> builds kind5 (split, signed with the service nsec) -> publishes synchronously.
//
// Strong-consistency criteria: if any kind5 fails on all relays it returns EventDeletionRelayPublishFailure;
// when no event matches it is treated as success, with DeletedCount=0 and EventIds=[].
func (s *EventDeletionService) DeleteMemberEvents(ctx *apicontext.ApiContext, channelID string, pubkeys []string, windowHours int) (*res.DeleteMemberEventsResponse, error) {
	logger := log.WithTraceIds(ctx.GetTraceId(), ctx.GetRootTraceId())

	if windowHours <= 0 {
		windowHours = defaultWindowHours
	}
	sinceSec := time.Now().Unix() - int64(windowHours)*3600

	// (1) Query the set of event ids to delete (all hits across the pubkeys merged).
	ids, err := s.repo.QueryDeletableEventIDs(ctx, channelID, pubkeys, sinceSec)
	if err != nil {
		return nil, xerror.WithCause(xerror.EventDeletionQueryFailure, fmt.Errorf("[EVENT_DELETION][QUERY_FAILURE] authors=%d: %w", len(pubkeys), err))
	}
	if len(ids) == 0 {
		// No messages in the last windowHours: idempotent success, no need to send kind5.
		return &res.DeleteMemberEventsResponse{DeletedCount: 0, EventIds: []string{}}, nil
	}

	sort.Strings(ids)

	// (2) Split the ids to build and sign kind5 (no DB; built early to shorten the time the transaction is held).
	// pubkey/id/sig are pre-signed with the service nsec so that publish results can be aggregated stably by event ID
	// (SendEventToRelays skips re-signing when Sig is non-empty).
	events := make([]nostr.Event, 0, (len(ids)+kind5MaxIDsPerEvent-1)/kind5MaxIDsPerEvent)
	for start := 0; start < len(ids); start += kind5MaxIDsPerEvent {
		end := start + kind5MaxIDsPerEvent
		if end > len(ids) {
			end = len(ids)
		}
		contentBytes, mErr := json.Marshal(ids[start:end])
		if mErr != nil {
			return nil, xerror.WithCause(xerror.EventDeletionRelayPublishFailure, fmt.Errorf("[EVENT_DELETION][MARSHAL_FAILURE]: %w", mErr))
		}
		ev := nostr.Event{
			Kind:      kind5DeletionKind,
			CreatedAt: nostr.Now(),
			Tags:      nostr.Tags{{"p", channelID}},
			Content:   string(contentBytes),
		}
		if sErr := ev.Sign(s.config.Relays.MossApiRequestPrikey); sErr != nil {
			return nil, xerror.WithCause(xerror.EventDeletionRelayPublishFailure, fmt.Errorf("[EVENT_DELETION][SIGN_FAILURE]: %w", sErr))
		}
		events = append(events, ev)
	}

	// (3)(4) Atomicity: the database delete (step 3) is placed inside a transaction, and its commit is gated by all kind5 events being published successfully.
	// kind5 failure -> roll back the delete (rows are restored) and return EventDeletionRelayPublishFailure, consistent with the channel side rolling back the block;
	// delete failure -> a database error. Note: it is a cross-schema write, and this service's database user needs DELETE permission on relay.event;
	// the transaction is held during the kind5 network publish (the rows to delete are locked), trading lock-holding time for cross-service consistency.
	tx, txErr := s.repo.BeginTx(ctx)
	if txErr != nil {
		return nil, xerror.WithCause(xerror.EventDeletionDeleteFailure, fmt.Errorf("[EVENT_DELETION][TX_BEGIN_FAILURE]: %w", txErr))
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	// (3) Delete from relay.event inside the transaction (not committed).
	affected, dErr := s.repo.DeleteEventsByIDsTx(ctx, tx, ids)
	if dErr != nil {
		return nil, xerror.WithCause(xerror.EventDeletionDeleteFailure, fmt.Errorf("[EVENT_DELETION][DELETE_FAILURE] ids=%d: %w", len(ids), dErr))
	}
	if affected != int64(len(ids)) {
		// Concurrency: some events have already been deleted elsewhere. Not an error, recorded for observability.
		logger.Warnf("[EVENT_DELETION][DELETE_PARTIAL] channel=%s affected=%d/%d", channelID, affected, len(ids))
	}

	// (4) Publish kind5 (tells subscribers to delete their local cache). If any one fails on all relays it returns EventDeletionRelayPublishFailure (defer rolls back the delete).
	// The error of SendEventToRelays is always nil and per-relay success / failure is in results; aggregate by EventID "at least 1 relay succeeded".
	results, _ := nostr_ext.SendEventToRelays(ctx, s.config, events)
	if failed := failedEventIDs(events, results); len(failed) > 0 {
		return nil, xerror.WithCause(xerror.EventDeletionRelayPublishFailure,
			fmt.Errorf("[EVENT_DELETION][RELAY_PUBLISH_FAILURE] failed=%d/%d, first error: %w", len(failed), len(events), firstRelayError(results)))
	}

	// All kind5 succeeded -> commit the delete. A commit failure is treated as a database error (a tiny residual window: the intended row deletion was rolled back because the commit failed).
	if cErr := tx.Commit(); cErr != nil {
		return nil, xerror.WithCause(xerror.EventDeletionDeleteFailure, fmt.Errorf("[EVENT_DELETION][TX_COMMIT_FAILURE]: %w", cErr))
	}
	committed = true

	logger.Infof("[EVENT_DELETION][SUCCESS] channel=%s authors=%d deleted=%d kind5=%d", channelID, len(pubkeys), len(ids), len(events))
	return &res.DeleteMemberEventsResponse{DeletedCount: len(ids), EventIds: ids}, nil
}

// failedEventIDs aggregates the publish results: returns the list of kind5 event ids that "failed on all relays".
// An event counts as successful as soon as at least 1 relay ACKs it; when all succeed it returns nil.
func failedEventIDs(events []nostr.Event, results []nostr_ext.RelaySendResult) []string {
	anySuccess := make(map[string]bool, len(events))
	for _, r := range results {
		if r.Success {
			anySuccess[r.EventID] = true
		}
	}
	var failed []string
	for _, e := range events {
		if !anySuccess[e.ID] {
			failed = append(failed, e.ID)
		}
	}
	return failed
}
