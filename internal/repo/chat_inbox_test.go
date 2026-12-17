package repo

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newChatInboxTestRepo(t *testing.T) (*ChatInboxRepo, sqlmock.Sqlmock) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	return &ChatInboxRepo{db: &infra.MossDBClient{RawDB: db}}, mock
}

func TestChatInboxQueryMemberChannels(t *testing.T) {
	repo, mock := newChatInboxTestRepo(t)

	// Assertion: it both checks membership with channel_id=ANY and JOINs channels to exclude disbanded ones (deleted_at IS NULL)
	mock.ExpectQuery(`channel_id = ANY[\s\S]*deleted_at IS NULL`).
		WithArgs("my_pubkey", pq.Array([]string{"a", "b", "c"})).
		WillReturnRows(sqlmock.NewRows([]string{"channel_id", "joined_epoch"}).
			AddRow("a", int64(1000)).
			AddRow("c", int64(2000)))

	got, err := repo.QueryMemberChannels(context.Background(), "my_pubkey", []string{"a", "b", "c"})
	require.NoError(t, err)
	assert.Equal(t, map[string]int64{"a": 1000, "c": 2000}, got)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestChatInboxQueryAllJoinedChannels(t *testing.T) {
	repo, mock := newChatInboxTestRepo(t)

	// Full enumeration likewise needs to JOIN channels to exclude disbanded channels
	mock.ExpectQuery(`JOIN mosavi_channel\.channels[\s\S]*left_at IS NULL[\s\S]*deleted_at IS NULL`).
		WithArgs("my_pubkey").
		WillReturnRows(sqlmock.NewRows([]string{"channel_id", "joined_epoch"}).
			AddRow("a", int64(1000)).
			AddRow("b", int64(2000)))

	got, err := repo.QueryAllJoinedChannels(context.Background(), "my_pubkey")
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, JoinedChannel{ChatID: "a", JoinedEpoch: 1000}, got[0])
	assert.Equal(t, JoinedChannel{ChatID: "b", JoinedEpoch: 2000}, got[1])
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestChatInboxQueryInbox(t *testing.T) {
	repo, mock := newChatInboxTestRepo(t)

	eventList := `[{"id":"ev1","pubkey":"pk","created_at":1717497650,"kind":4001,"tags":[["p","a"]],"content":"hi","sig":"s"}]`
	// Arguments: chatIDs / lastReadAts / joinedEpochs / myPubkey / sinceSec
	mock.ExpectQuery(`FROM relay\.event[\s\S]*relay\.extract_p_tag_value`).
		WithArgs(
			pq.Array([]string{"a", "b"}),
			pq.Array([]int64{0, 100}),
			pq.Array([]int64{1000, 2000}),
			"my_pubkey",
			int64(1717497000),
		).
		WillReturnRows(sqlmock.NewRows([]string{"chat_id", "unread_count", "event_list"}).
			AddRow("a", 254, []byte(eventList)). // the real count is not capped and may exceed 100
			AddRow("b", 0, nil))                 // no new events: json_agg returns NULL

	rows, err := repo.QueryInbox(context.Background(), "my_pubkey",
		[]string{"a", "b"}, []int64{0, 100}, []int64{1000, 2000}, int64(1717497000))
	require.NoError(t, err)
	require.Len(t, rows, 2)

	assert.Equal(t, "a", rows[0].ChatID)
	assert.Equal(t, 254, rows[0].UnreadCount)
	assert.JSONEq(t, eventList, string(rows[0].EventListJSON))

	assert.Equal(t, "b", rows[1].ChatID)
	assert.Equal(t, 0, rows[1].UnreadCount)
	assert.Nil(t, rows[1].EventListJSON)

	assert.NoError(t, mock.ExpectationsWereMet())
}
