package repo

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newChatMessageTestRepo(t *testing.T) (*ChatMessageRepo, sqlmock.Sqlmock) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	return &ChatMessageRepo{db: &infra.MossDBClient{RawDB: db}}, mock
}

const sampleEventsJSON = `[{"id":"ev1","pubkey":"pk","created_at":1717497650,"kind":4001,"tags":[["p","a"]],"content":"hi","sig":"s"}]`

func TestChatMessageQueryEventsSince(t *testing.T) {
	repo, mock := newChatMessageTestRepo(t)

	mock.ExpectQuery(`deleted_at IS NULL[\s\S]*json_agg[\s\S]*relay\.extract_p_tag_value`).
		WithArgs("my_pubkey", int64(1717497000), 501).
		WillReturnRows(sqlmock.NewRows([]string{"json_agg"}).AddRow([]byte(sampleEventsJSON)))

	data, err := repo.QueryEventsSince(context.Background(), "my_pubkey", 1717497000, 501)
	require.NoError(t, err)
	assert.JSONEq(t, sampleEventsJSON, string(data))
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestChatMessageQueryEventsSinceNull(t *testing.T) {
	repo, mock := newChatMessageTestRepo(t)

	// No events: json_agg returns NULL
	mock.ExpectQuery(`deleted_at IS NULL[\s\S]*json_agg[\s\S]*relay\.extract_p_tag_value`).
		WithArgs("my_pubkey", int64(0), 501).
		WillReturnRows(sqlmock.NewRows([]string{"json_agg"}).AddRow(nil))

	data, err := repo.QueryEventsSince(context.Background(), "my_pubkey", 0, 501)
	require.NoError(t, err)
	assert.Nil(t, data)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestChatMessageQueryChannelMessagesAfter(t *testing.T) {
	repo, mock := newChatMessageTestRepo(t)

	mock.ExpectQuery(`deleted_at IS NULL[\s\S]*relay\.extract_p_tag_value[\s\S]*e\.created_at >= \$3`). // exclude disbanded + p-tag equality + after uses >=
														WithArgs("my_pubkey", "chatA", int64(1717497000), 50).
														WillReturnRows(sqlmock.NewRows([]string{"json_agg"}).AddRow([]byte(sampleEventsJSON)))

	data, err := repo.QueryChannelMessages(context.Background(), "my_pubkey", "chatA", 1717497000, false, 50)
	require.NoError(t, err)
	assert.JSONEq(t, sampleEventsJSON, string(data))
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestChatMessageQueryChannelMessagesBefore(t *testing.T) {
	repo, mock := newChatMessageTestRepo(t)

	mock.ExpectQuery(`deleted_at IS NULL[\s\S]*relay\.extract_p_tag_value[\s\S]*e\.created_at <= \$3`). // exclude disbanded + p-tag equality + before uses <= (inner DESC)
														WithArgs("my_pubkey", "chatA", int64(1717497000), 50).
														WillReturnRows(sqlmock.NewRows([]string{"json_agg"}).AddRow([]byte(sampleEventsJSON)))

	data, err := repo.QueryChannelMessages(context.Background(), "my_pubkey", "chatA", 1717497000, true, 50)
	require.NoError(t, err)
	assert.JSONEq(t, sampleEventsJSON, string(data))
	assert.NoError(t, mock.ExpectationsWereMet())
}
