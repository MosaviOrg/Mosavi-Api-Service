package service

import (
	"encoding/json"
	"fmt"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
	"github.com/google/uuid"
)

const (
	// defaultInboxChannels is the default number of channels per page (also the slice granularity); can be overridden by config.Basic.ChatInboxPageSize (e.g. 10 in a test environment)
	defaultInboxChannels = 100
	// maxInboxChannelsTotal is the upper limit of the total number of channels uploaded on the first request
	maxInboxChannelsTotal = 2000
)

// inboxPageSize is the number of channels per page: when the configured ChatInboxPageSize>0 it is used, otherwise the default 100.
func inboxPageSize() int {
	if n := config.EnvConfig.Basic.ChatInboxPageSize; n > 0 {
		return n
	}
	return defaultInboxChannels
}

// ChatInboxService aggregated channel message pull
type ChatInboxService struct {
	repo  *repo.ChatInboxRepo
	redis *infra.Redis
}

func NewChatInboxService(r *repo.ChatInboxRepo, redis *infra.Redis) *ChatInboxService {
	return &ChatInboxService{repo: r, redis: redis}
}

// GetInbox channel inbox: paged session by requestId.
//
// First request (no requestId): validate all channels -> membership check -> store the Redis session -> return requestId + page 1.
// Paging request (with requestId): read the session -> verify pubkey -> query the slice for the page -> return.
func (s *ChatInboxService) GetInbox(ctx *apicontext.ApiContext, params req.ChatInboxParams, myPubkey string) (*res.ChatInboxResponse, error) {
	if params.RequestID != "" {
		return s.getInboxPage(ctx, params, myPubkey)
	}
	return s.getInboxFirst(ctx, params, myPubkey)
}

// getInboxFirst first request: membership check + create the session + return page 1.
func (s *ChatInboxService) getInboxFirst(ctx *apicontext.ApiContext, params req.ChatInboxParams, myPubkey string) (*res.ChatInboxResponse, error) {

	if err := validateChatInboxFirst(params); err != nil {
		return nil, err
	}

	members, err := s.buildFirstMembers(ctx, myPubkey, params)
	if err != nil {
		return nil, err
	}

	// Drop empty channels before paging (no unread and no events), so that non-empty channels on later pages move up and a page is not left short by empty entries.
	members, err = s.filterNonEmptyMembers(ctx, myPubkey, members, params.Since)
	if err != nil {
		return nil, xerror.WithCause(xerror.ChannelInboxEventQueryFailure, fmt.Errorf("[CHAT_INBOX][NONEMPTY_FILTER_FAILURE]: %w", err))
	}

	requestID := uuid.NewString()
	session := infra.InboxSession{Pubkey: myPubkey, Since: params.Since, Members: members}
	if err := s.redis.SetInboxSession(requestID, session, infra.InboxSessionTTL); err != nil {
		return nil, xerror.WithCause(xerror.InternalServerError, fmt.Errorf("[CHAT_INBOX][SESSION_SET_FAILURE]: %w", err))
	}

	return s.buildPageResponse(ctx, requestID, &session, 1)
}

// getInboxPage paging request: read the session + verify pubkey + query the slice.
func (s *ChatInboxService) getInboxPage(ctx *apicontext.ApiContext, params req.ChatInboxParams, myPubkey string) (*res.ChatInboxResponse, error) {
	logger := log.WithTraceIds(ctx.GetTraceId(), ctx.GetRootTraceId())

	if params.Page < 1 {
		return nil, xerror.RequestParamsValidateError
	}

	session, err := s.redis.GetInboxSession(params.RequestID)
	if err != nil {
		return nil, xerror.WithCause(xerror.InternalServerError, fmt.Errorf("[CHAT_INBOX][SESSION_GET_FAILURE]: %w", err))
	}
	if session == nil || session.Pubkey != myPubkey {
		return nil, xerror.ChannelInboxSessionExpired
	}

	// Renew the TTL while paging so that it does not expire midway (best-effort)
	if err := s.redis.ExtendInboxSessionTTL(params.RequestID, infra.InboxSessionTTL); err != nil {
		logger.Warnf("[CHAT_INBOX][SESSION_TTL_EXTEND_FAILURE] err=%s", log.SafeErr(err))
	}

	return s.buildPageResponse(ctx, params.RequestID, session, params.Page)
}

// buildFirstMembers assembles the member channel list of the first request (including joined_epoch + lastReadAt, keeping the order).
//   - channels non-empty: check membership against the list uploaded by the client and keep the joined channels (same order as the input); lastReadAt comes from the client.
//   - channels empty: full-enumeration mode - the server takes "all" joined channels of myPubkey (ordered by updated_at DESC),
//     and lastReadAt is always set to 0 (the client did not upload read positions, so all events not from the user since joining count as unread).
func (s *ChatInboxService) buildFirstMembers(ctx *apicontext.ApiContext, myPubkey string, params req.ChatInboxParams) ([]infra.InboxSessionMember, error) {

	if len(params.Channels) == 0 {
		joined, err := s.repo.QueryAllJoinedChannels(ctx, myPubkey)
		if err != nil {
			return nil, xerror.WithCause(xerror.ChannelInboxMemberQueryFailure, fmt.Errorf("[CHAT_INBOX][MEMBER_QUERY_FAILURE]: %w", err))
		}
		members := make([]infra.InboxSessionMember, len(joined))
		for i, jc := range joined {
			members[i] = infra.InboxSessionMember{
				ChatID:      jc.ChatID,
				LastReadAt:  0,
				JoinedEpoch: jc.JoinedEpoch,
			}
		}
		return members, nil
	}

	chatIDs := make([]string, len(params.Channels))
	for i, c := range params.Channels {
		chatIDs[i] = c.ChatID
	}
	joinedEpochs, err := s.repo.QueryMemberChannels(ctx, myPubkey, chatIDs)
	if err != nil {
		return nil, xerror.WithCause(xerror.ChannelInboxMemberQueryFailure, fmt.Errorf("[CHAT_INBOX][MEMBER_QUERY_FAILURE]: %w", err))
	}

	// Keep the member channels in input order (including joined_epoch + lastReadAt)
	members := make([]infra.InboxSessionMember, 0, len(params.Channels))
	for _, c := range params.Channels {
		epoch, ok := joinedEpochs[c.ChatID]
		if !ok {
			continue
		}
		members = append(members, infra.InboxSessionMember{
			ChatID:      c.ChatID,
			LastReadAt:  c.LastReadAt,
			JoinedEpoch: epoch,
		})
	}
	return members, nil
}

// filterNonEmptyMembers drops empty channels before paging: keeps the members that "have unread or have events" (keeping the original order).
// An empty set returns an empty slice directly. The criteria are the same as QueryInbox (see repo.FilterNonEmptyChannels).
func (s *ChatInboxService) filterNonEmptyMembers(ctx *apicontext.ApiContext, myPubkey string, members []infra.InboxSessionMember, since int64) ([]infra.InboxSessionMember, error) {
	if len(members) == 0 {
		return members, nil
	}

	chatIDs := make([]string, len(members))
	lastReadAts := make([]int64, len(members))
	epochs := make([]int64, len(members))
	for i, m := range members {
		chatIDs[i] = m.ChatID
		lastReadAts[i] = m.LastReadAt
		epochs[i] = m.JoinedEpoch
	}

	nonEmpty, err := s.repo.FilterNonEmptyChannels(ctx, myPubkey, chatIDs, lastReadAts, epochs, since/1000)
	if err != nil {
		return nil, err
	}

	keep := make(map[string]struct{}, len(nonEmpty))
	for _, id := range nonEmpty {
		keep[id] = struct{}{}
	}
	filtered := make([]infra.InboxSessionMember, 0, len(nonEmpty))
	for _, m := range members {
		if _, ok := keep[m.ChatID]; ok {
			filtered = append(filtered, m)
		}
	}
	return filtered, nil
}

// buildPageResponse takes the channels of page `page` of the session, queries unread + latest events and assembles the response.
func (s *ChatInboxService) buildPageResponse(ctx *apicontext.ApiContext, requestID string, session *infra.InboxSession, page int) (*res.ChatInboxResponse, error) {

	pageMembers, totalPages, hasMore := paginateMembers(session.Members, page, inboxPageSize())

	resp := &res.ChatInboxResponse{
		RequestID:  requestID,
		Page:       page,
		TotalPages: totalPages,
		HasMore:    hasMore,
		NextSince:  session.Since,
		List:       []res.ChatInboxItem{},
	}
	if len(pageMembers) == 0 {
		return resp, nil
	}

	chatIDs := make([]string, len(pageMembers))
	lastReadAts := make([]int64, len(pageMembers))
	epochs := make([]int64, len(pageMembers))
	for i, m := range pageMembers {
		chatIDs[i] = m.ChatID
		lastReadAts[i] = m.LastReadAt
		epochs[i] = m.JoinedEpoch
	}

	rows, err := s.repo.QueryInbox(ctx, session.Pubkey, chatIDs, lastReadAts, epochs, session.Since/1000)
	if err != nil {
		return nil, xerror.WithCause(xerror.ChannelInboxEventQueryFailure, fmt.Errorf("[CHAT_INBOX][EVENT_QUERY_FAILURE]: %w", err))
	}

	items, err := buildChatInboxItems(rows)
	if err != nil {
		return nil, xerror.WithCause(xerror.ChannelInboxEventQueryFailure, fmt.Errorf("[CHAT_INBOX][EVENT_PARSE_FAILURE]: %w", err))
	}

	resp.List = items
	resp.NextSince = computeNextSince(items, session.Since)
	return resp, nil
}

// validateChatInboxFirst validates the first request: since is non-negative; channels total <=2000, chatId non-empty and not duplicated, lastReadAt >= 0.
// An empty channels = full-enumeration mode (the server takes all joined channels itself) and is valid. Violating any returns 4602.
func validateChatInboxFirst(params req.ChatInboxParams) error {
	if params.Since < 0 {
		return xerror.RequestParamsValidateError
	}
	if len(params.Channels) > maxInboxChannelsTotal {
		return xerror.RequestParamsValidateError
	}
	seen := make(map[string]struct{}, len(params.Channels))
	for _, c := range params.Channels {
		if c.ChatID == "" || c.LastReadAt < 0 {
			return xerror.RequestParamsValidateError
		}
		if _, dup := seen[c.ChatID]; dup {
			return xerror.RequestParamsValidateError
		}
		seen[c.ChatID] = struct{}{}
	}
	return nil
}

// paginateMembers takes the members of page `page` (starting from 1) and returns the slice, the total number of pages and whether there is a next page.
// An out-of-range page returns an empty slice (hasMore=false).
func paginateMembers(members []infra.InboxSessionMember, page, pageSize int) ([]infra.InboxSessionMember, int, bool) {
	totalPages := (len(members) + pageSize - 1) / pageSize
	start := (page - 1) * pageSize
	if start < 0 || start >= len(members) {
		return nil, totalPages, false
	}
	end := min(start+pageSize, len(members))
	return members[start:end], totalPages, page < totalPages
}

// buildChatInboxItems assembles query rows into response items:
// it parses the event array of json_agg (NULL is normalized to an empty array), and lastEventAt/lastEventId are taken from the latest one (eventList[0]).
// Empty channels (unreadCount==0 && eventList empty) were already dropped before paging on the first request (see filterNonEmptyMembers);
// here they are dropped once more as a safety net, to handle channels that turn from non-empty to empty during the session.
func buildChatInboxItems(rows []repo.ChatInboxRow) ([]res.ChatInboxItem, error) {
	items := make([]res.ChatInboxItem, 0, len(rows))
	for _, row := range rows {
		item := res.ChatInboxItem{
			ChatID:      row.ChatID,
			UnreadCount: row.UnreadCount,
			EventList:   []res.ChatInboxEvent{},
		}
		if len(row.EventListJSON) > 0 {
			if err := json.Unmarshal(row.EventListJSON, &item.EventList); err != nil {
				return nil, err
			}
		}
		if item.UnreadCount == 0 && len(item.EventList) == 0 {
			continue
		}
		if len(item.EventList) > 0 {
			item.LastEventAt = item.EventList[0].CreatedAt
			item.LastEventID = item.EventList[0].ID
		}
		items = append(items, item)
	}
	return items, nil
}

// computeNextSince takes the maximum created_at (seconds) of all events in this response *1000 as the since of the next round (13-digit milliseconds);
// when there are no events it echoes the session since (the cursor does not advance).
func computeNextSince(items []res.ChatInboxItem, sinceIn int64) int64 {
	var maxCreated int64
	for _, it := range items {
		for _, e := range it.EventList {
			if e.CreatedAt > maxCreated {
				maxCreated = e.CreatedAt
			}
		}
	}
	if maxCreated == 0 {
		return sinceIn
	}
	return maxCreated * 1000
}
