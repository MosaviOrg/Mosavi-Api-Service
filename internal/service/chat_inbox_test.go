package service

import (
	"strconv"
	"testing"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateChatInboxFirst(t *testing.T) {
	tooMany := make([]req.ChatInboxChannelParams, maxInboxChannelsTotal+1)
	for i := range tooMany {
		tooMany[i] = req.ChatInboxChannelParams{ChatID: "ch" + strconv.Itoa(i), LastReadAt: 0}
	}

	invalid := map[string]req.ChatInboxParams{
		"channels exceeds 2000": {Channels: tooMany},
		"chatId empty":          {Channels: []req.ChatInboxChannelParams{{ChatID: "", LastReadAt: 0}}},
		"chatId duplicated":     {Channels: []req.ChatInboxChannelParams{{ChatID: "a"}, {ChatID: "a", LastReadAt: 10}}},
		"lastReadAt negative":   {Channels: []req.ChatInboxChannelParams{{ChatID: "a", LastReadAt: -1}}},
		"since negative":        {Since: -1, Channels: []req.ChatInboxChannelParams{{ChatID: "a"}}},
	}
	for desc, params := range invalid {
		t.Run(desc, func(t *testing.T) {
			assert.Equal(t, xerror.RequestParamsValidateError, validateChatInboxFirst(params), desc)
		})
	}

	t.Run("valid first request", func(t *testing.T) {
		err := validateChatInboxFirst(req.ChatInboxParams{
			Since: 1717497650123,
			Channels: []req.ChatInboxChannelParams{
				{ChatID: "a", LastReadAt: 0},
				{ChatID: "b", LastReadAt: 1717497650},
			},
		})
		assert.NoError(t, err)
	})

	t.Run("channels empty (full-enumeration mode)", func(t *testing.T) {
		// channels empty = full-enumeration mode, valid (the server takes all joined channels itself)
		assert.NoError(t, validateChatInboxFirst(req.ChatInboxParams{Since: 0}))
	})
}

func TestPaginateMembers(t *testing.T) {
	mk := func(n int) []infra.InboxSessionMember {
		out := make([]infra.InboxSessionMember, n)
		for i := range out {
			out[i] = infra.InboxSessionMember{ChatID: "ch" + strconv.Itoa(i)}
		}
		return out
	}

	t.Run("page 1 full + there is a next page", func(t *testing.T) {
		page, total, more := paginateMembers(mk(250), 1, 100)
		assert.Len(t, page, 100)
		assert.Equal(t, 3, total)
		assert.True(t, more)
		assert.Equal(t, "ch0", page[0].ChatID)
	})

	t.Run("last page not full + no next page", func(t *testing.T) {
		page, total, more := paginateMembers(mk(250), 3, 100)
		assert.Len(t, page, 50)
		assert.Equal(t, 3, total)
		assert.False(t, more)
		assert.Equal(t, "ch200", page[0].ChatID)
	})

	t.Run("page out of range returns empty", func(t *testing.T) {
		page, total, more := paginateMembers(mk(250), 4, 100)
		assert.Empty(t, page)
		assert.Equal(t, 3, total)
		assert.False(t, more)
	})

	t.Run("empty members", func(t *testing.T) {
		page, total, more := paginateMembers(nil, 1, 100)
		assert.Empty(t, page)
		assert.Equal(t, 0, total)
		assert.False(t, more)
	})
}

func TestBuildChatInboxItems(t *testing.T) {
	t.Run("channels with unreadCount=0 and empty events are dropped", func(t *testing.T) {
		items, err := buildChatInboxItems([]repo.ChatInboxRow{
			{ChatID: "a", UnreadCount: 0, EventListJSON: nil},
		})
		require.NoError(t, err)
		assert.Empty(t, items)
	})

	t.Run("with unread but NULL events is still kept, normalized to an empty array", func(t *testing.T) {
		items, err := buildChatInboxItems([]repo.ChatInboxRow{
			{ChatID: "a", UnreadCount: 3, EventListJSON: nil},
		})
		require.NoError(t, err)
		require.Len(t, items, 1)
		assert.Equal(t, "a", items[0].ChatID)
		assert.Equal(t, 3, items[0].UnreadCount)
		assert.NotNil(t, items[0].EventList)
		assert.Empty(t, items[0].EventList)
		assert.Equal(t, int64(0), items[0].LastEventAt)
		assert.Equal(t, "", items[0].LastEventID)
	})

	t.Run("lastEventAt/lastEventId take the latest one (eventList[0], DESC)", func(t *testing.T) {
		eventList := `[
			{"id":"ev2","pubkey":"pk1","created_at":200,"kind":4001,"tags":[["p","a"],["msg_type","1"]],"content":"hi","sig":"s2"},
			{"id":"ev1","pubkey":"pk2","created_at":100,"kind":4001,"tags":[["p","a"],["msg_type","10"]],"content":"","sig":"s1"}
		]`
		items, err := buildChatInboxItems([]repo.ChatInboxRow{
			{ChatID: "a", UnreadCount: 1, EventListJSON: []byte(eventList)},
		})
		require.NoError(t, err)
		require.Len(t, items, 1)
		assert.Equal(t, 1, items[0].UnreadCount)
		require.Len(t, items[0].EventList, 2)
		assert.Equal(t, int64(200), items[0].LastEventAt)
		assert.Equal(t, "ev2", items[0].LastEventID)
		assert.Equal(t, [][]string{{"p", "a"}, {"msg_type", "1"}}, items[0].EventList[0].Tags)
	})

	t.Run("invalid event_list JSON returns an error", func(t *testing.T) {
		_, err := buildChatInboxItems([]repo.ChatInboxRow{
			{ChatID: "a", EventListJSON: []byte(`{broken`)},
		})
		assert.Error(t, err)
	})
}

func TestComputeNextSince(t *testing.T) {
	t.Run("no events echoes the input since", func(t *testing.T) {
		items := []res.ChatInboxItem{{ChatID: "a", EventList: []res.ChatInboxEvent{}}}
		assert.Equal(t, int64(1717497650123), computeNextSince(items, 1717497650123))
	})

	t.Run("takes the global maximum created_at × 1000 (milliseconds)", func(t *testing.T) {
		items := []res.ChatInboxItem{
			{ChatID: "a", EventList: []res.ChatInboxEvent{{CreatedAt: 1717497650}, {CreatedAt: 1717497600}}},
			{ChatID: "b", EventList: []res.ChatInboxEvent{{CreatedAt: 1717497826}}}, // global maximum
		}
		assert.Equal(t, int64(1717497826000), computeNextSince(items, 0))
	})
}
