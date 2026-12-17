package service

import (
	"testing"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseChatEvents(t *testing.T) {
	t.Run("NULL is normalized to an empty slice", func(t *testing.T) {
		ev, err := parseChatEvents(nil)
		require.NoError(t, err)
		assert.NotNil(t, ev)
		assert.Empty(t, ev)
	})
	t.Run("parse the event array", func(t *testing.T) {
		ev, err := parseChatEvents([]byte(`[{"id":"a","created_at":100,"kind":4001}]`))
		require.NoError(t, err)
		require.Len(t, ev, 1)
		assert.Equal(t, "a", ev[0].ID)
		assert.Equal(t, int64(100), ev[0].CreatedAt)
	})
	t.Run("invalid JSON returns an error", func(t *testing.T) {
		_, err := parseChatEvents([]byte(`{broken`))
		assert.Error(t, err)
	})
}

func TestLastEventNextSince(t *testing.T) {
	t.Run("empty echoes the input since", func(t *testing.T) {
		assert.Equal(t, int64(1717497650123), lastEventNextSince(nil, 1717497650123))
	})
	t.Run("ASC last created_at × 1000", func(t *testing.T) {
		ev := []res.ChatInboxEvent{{CreatedAt: 1717497600}, {CreatedAt: 1717497650}}
		assert.Equal(t, int64(1717497650000), lastEventNextSince(ev, 0))
	})
}

func TestDirectionNextSince(t *testing.T) {
	ev := []res.ChatInboxEvent{{CreatedAt: 100}, {CreatedAt: 200}} // ASC

	t.Run("after -> last (max) × 1000", func(t *testing.T) {
		assert.Equal(t, int64(200000), directionNextSince(ev, false, 0))
	})
	t.Run("before -> first (min) × 1000", func(t *testing.T) {
		assert.Equal(t, int64(100000), directionNextSince(ev, true, 0))
	})
	t.Run("empty echoes the input since", func(t *testing.T) {
		assert.Equal(t, int64(5), directionNextSince(nil, true, 5))
	})
}
