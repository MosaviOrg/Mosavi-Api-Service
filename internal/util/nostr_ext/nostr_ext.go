package nostr_ext

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/nbd-wtf/go-nostr"
)

// relayFailures bounds the WARN lines of per-relay connect / publish / query failures: callers aggregate the results
// per request, these lines show a relay that keeps failing (one WARN per minute, the rest at DEBUG).
var relayFailures = log.NewLimiter(time.Minute)

type RelaySendResult struct {
	RelayURL string
	EventID  string
	Success  bool
	Error    error
}

func BuildUserAccountDeactivateEvent(ctx *apicontext.ApiContext, config config.Env, paramsEvent req.NostrEvent) (*nostr.Event, error) {
	ctx.Trace()

	event := nostr.Event{
		ID:        paramsEvent.ID,
		PubKey:    paramsEvent.Pubkey,
		Kind:      paramsEvent.Kind,
		Content:   paramsEvent.Content,
		CreatedAt: nostr.Timestamp(paramsEvent.CreatedAt),
		Sig:       paramsEvent.Sig,
	}

	return &event, nil
}

// BuildEvent builds a go-nostr event (including Tags) from the request NostrEvent.
// Difference from BuildUserAccountDeactivateEvent: it keeps Tags, ensuring CheckSignature verifies events with tags correctly.
func BuildEvent(paramsEvent req.NostrEvent) *nostr.Event {
	tags := make(nostr.Tags, 0, len(paramsEvent.Tags))
	for _, t := range paramsEvent.Tags {
		tags = append(tags, nostr.Tag(t))
	}
	return &nostr.Event{
		ID:        paramsEvent.ID,
		PubKey:    paramsEvent.Pubkey,
		CreatedAt: nostr.Timestamp(paramsEvent.CreatedAt),
		Kind:      paramsEvent.Kind,
		Tags:      tags,
		Content:   paramsEvent.Content,
		Sig:       paramsEvent.Sig,
	}
}

func SendEventToRelays(ctx *apicontext.ApiContext, config config.Env, events []nostr.Event) ([]RelaySendResult, error) {
	ctx.Trace()
	logger := log.WithTraceIds(ctx.GetTraceId(), ctx.GetRootTraceId())

	var (
		wg        sync.WaitGroup
		results   = make([]RelaySendResult, 0)
		resultMux sync.Mutex
	)
	relays := config.Relays.MossRelays
	for _, e := range events {
		event := e
		if event.Sig == "" {
			if err := event.Sign(config.Relays.MossApiRequestPrikey); err != nil {
				logger.Errorf("[SendEventToRelays] sign event failed, kind=%d: %v", event.Kind, err)
				resultMux.Lock()
				for _, url := range relays {
					results = append(results, RelaySendResult{
						RelayURL: url,
						EventID:  event.ID,
						Success:  false,
						Error:    fmt.Errorf("sign error: %w", err),
					})
				}
				resultMux.Unlock()
				continue
			}
		} else {
			logger.Debugf("[SendEventToRelays] event already signed: id=%s", event.ID)
		}

		for _, url := range relays {
			wg.Add(1)

			go func(event nostr.Event, url string) {
				defer wg.Done()

				defer func() {
					if r := recover(); r != nil {
						err := fmt.Errorf("panic: %v", r)
						log.Recovered(logger, "SendEventToRelays relay="+log.Scrub(url), r)

						resultMux.Lock()
						results = append(results, RelaySendResult{
							RelayURL: url,
							EventID:  event.ID,
							Success:  false,
							Error:    err,
						})
						resultMux.Unlock()
					}
				}()

				relayCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
				defer cancel()

				relay, err := nostr.RelayConnect(relayCtx, url)
				if err != nil {
					relayFailures.Warnf(logger, "[SendEventToRelays] connect failed, relay=%s: %s", log.Scrub(url), log.SafeErr(err))
					resultMux.Lock()
					results = append(results, RelaySendResult{
						RelayURL: url,
						EventID:  event.ID,
						Success:  false,
						Error:    err,
					})
					resultMux.Unlock()
					return
				}
				defer func() {
					if err := relay.Close(); err != nil {
						logger.Debugf("[SendEventToRelays] close relay connection failed, relay=%s: %s", log.Scrub(url), log.SafeErr(err))
					}
				}()

				if err := relay.Publish(relayCtx, event); err != nil {
					relayFailures.Warnf(logger, "[SendEventToRelays] publish failed, event=%s relay=%s: %s", event.ID, log.Scrub(url), log.SafeErr(err))
					resultMux.Lock()
					results = append(results, RelaySendResult{
						RelayURL: url,
						EventID:  event.ID,
						Success:  false,
						Error:    err,
					})
					resultMux.Unlock()
				} else {
					logger.Debugf("[SendEventToRelays] published event=%s relay=%s", event.ID, log.Scrub(url))
					resultMux.Lock()
					results = append(results, RelaySendResult{
						RelayURL: url,
						EventID:  event.ID,
						Success:  true,
						Error:    nil,
					})
					resultMux.Unlock()
				}
			}(event, url)
		}
	}
	wg.Wait()
	return results, nil
}

func QueryEventOnRelays(ctx *apicontext.ApiContext, config config.Env, eventID string) ([]*nostr.Event, error) {
	ctx.Trace()
	logger := log.WithTraceIds(ctx.GetTraceId(), ctx.GetRootTraceId())

	var (
		wg        sync.WaitGroup
		results   []*nostr.Event
		resultMux sync.Mutex
		relays    = config.Relays.MossRelays
	)

	for _, url := range relays {
		wg.Add(1)
		go func(url string) {
			defer wg.Done()

			relayCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()

			relay, err := nostr.RelayConnect(relayCtx, url)
			if err != nil {
				relayFailures.Warnf(logger, "[QueryEventOnRelays] connect failed, relay=%s: %s", log.Scrub(url), log.SafeErr(err))
				return
			}
			defer func() {
				if err := relay.Close(); err != nil {
					logger.Debugf("[QueryEventOnRelays] close relay connection failed, relay=%s: %s", log.Scrub(url), log.SafeErr(err))
				}
			}()

			// Query event by ID
			filter := nostr.Filter{IDs: []string{eventID}, Limit: 1}
			events, err := relay.QuerySync(relayCtx, filter)
			if err != nil {
				relayFailures.Warnf(logger, "[QueryEventOnRelays] query failed, relay=%s: %s", log.Scrub(url), log.SafeErr(err))
				return
			}

			if len(events) > 0 {
				resultMux.Lock()
				results = append(results, events[0])
				resultMux.Unlock()
			}
		}(url)
	}

	wg.Wait()
	if len(results) == 0 {
		return make([]*nostr.Event, 0), nil
	}
	return results, nil
}
