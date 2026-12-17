package repo

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChatSchemasDefault(t *testing.T) {
	q := chatSchemas{}.sql("FROM {channel_schema}.channel_members JOIN {relay_schema}.event WHERE {relay_schema}.extract_p_tag_value(tags)")
	assert.Equal(t, "FROM mosavi_channel.channel_members JOIN relay.event WHERE relay.extract_p_tag_value(tags)", q)
}

func TestChatSchemasFromConfig(t *testing.T) {
	var cfg config.Env
	cfg.Sql.ChannelPath = "other_channel"
	cfg.Sql.RelayPath = "other_relay"

	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	repo := NewChatMessageRepo(&infra.MossDBClient{RawDB: db}, cfg)

	mock.ExpectQuery(`FROM other_channel\.channel_members[\s\S]*JOIN other_channel\.channels[\s\S]*JOIN other_relay\.event e[\s\S]*other_relay\.extract_p_tag_value`).
		WithArgs("my_pubkey", int64(0), 501).
		WillReturnRows(sqlmock.NewRows([]string{"json_agg"}).AddRow(nil))

	_, err = repo.QueryEventsSince(context.Background(), "my_pubkey", 0, 501)
	require.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}
