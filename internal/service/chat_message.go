package service

import (
	"encoding/json"
	"fmt"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
)

// maxEventsSyncLimit server-side cap of endpoint 1, message sync
const maxEventsSyncLimit = 500

// ChatMessageService channel message sync / history query
type ChatMessageService struct {
	repo *repo.ChatMessageRepo
}

func NewChatMessageService(r *repo.ChatMessageRepo) *ChatMessageService {
	return &ChatMessageService{repo: r}
}

// SyncEvents endpoint 1: incrementally syncs the channel events a user has received.
// All joined channels with created_at >= since/1000, ASC, capped at 500 (fetch 501 to probe hasMore).
func (s *ChatMessageService) SyncEvents(ctx *apicontext.ApiContext, params req.EventsSyncParams, myPubkey string) (*res.ChatEventsResponse, error) {

	data, err := s.repo.QueryEventsSince(ctx, myPubkey, params.Since/1000, maxEventsSyncLimit+1)
	if err != nil {
		return nil, xerror.WithCause(xerror.ChannelInboxEventQueryFailure, fmt.Errorf("[CHAT_MSG_SYNC][QUERY_FAILURE]: %w", err))
	}

	events, err := parseChatEvents(data)
	if err != nil {
		return nil, xerror.WithCause(xerror.ChannelInboxEventQueryFailure, fmt.Errorf("[CHAT_MSG_SYNC][PARSE_FAILURE]: %w", err))
	}

	hasMore := len(events) > maxEventsSyncLimit
	if hasMore {
		events = events[:maxEventsSyncLimit]
	}

	return &res.ChatEventsResponse{
		Events:    events,
		NextSince: lastEventNextSince(events, params.Since),
		HasMore:   hasMore,
	}, nil
}

// QueryMessages endpoint 2: single-channel history paging backward / forward.
func (s *ChatMessageService) QueryMessages(ctx *apicontext.ApiContext, params req.ChannelMessagesParams, myPubkey string) (*res.ChatEventsResponse, error) {

	before := params.Direction == "before"
	data, err := s.repo.QueryChannelMessages(ctx, myPubkey, params.ChatID, params.Since/1000, before, params.PageSize)
	if err != nil {
		return nil, xerror.WithCause(xerror.ChannelInboxEventQueryFailure, fmt.Errorf("[CHAT_MSG_HISTORY][QUERY_FAILURE]: %w", err))
	}

	events, err := parseChatEvents(data)
	if err != nil {
		return nil, xerror.WithCause(xerror.ChannelInboxEventQueryFailure, fmt.Errorf("[CHAT_MSG_HISTORY][PARSE_FAILURE]: %w", err))
	}

	return &res.ChatEventsResponse{
		Events:    events,
		NextSince: directionNextSince(events, before, params.Since),
		HasMore:   len(events) == params.PageSize,
	}, nil
}

// parseChatEvents parses the json_agg event array (NULL/empty is normalized to an empty slice).
func parseChatEvents(data []byte) ([]res.ChatInboxEvent, error) {
	events := []res.ChatInboxEvent{}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &events); err != nil {
			return nil, err
		}
	}
	return events, nil
}

// lastEventNextSince events are in created_at ASC: nextSince = created_at of the last one (max) × 1000; when empty it echoes the input since.
func lastEventNextSince(events []res.ChatInboxEvent, sinceIn int64) int64 {
	if len(events) == 0 {
		return sinceIn
	}
	return events[len(events)-1].CreatedAt * 1000
}

// directionNextSince events are in created_at ASC: after -> the last one (max); before -> the first one (min); × 1000; when empty it echoes the input since.
func directionNextSince(events []res.ChatInboxEvent, before bool, sinceIn int64) int64 {
	if len(events) == 0 {
		return sinceIn
	}
	if before {
		return events[0].CreatedAt * 1000
	}
	return events[len(events)-1].CreatedAt * 1000
}
