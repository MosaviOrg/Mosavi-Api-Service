package repo

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// unit test of buildBatchUpsertQuery (backfill batch upsert): verifies that name_romaji/name_group
// enter the column set/SET, the argument order and the number of placeholders - preventing runtime SQL errors from misaligned columns / arguments.

// Column order per row: pubkey,name,name_romaji,name_group,avatar,about,nip05,lud16,gender,location,deleted,created_at,raw_content,parse_ok,inserted_at
func TestBuildBatchUpsertQuery_SingleRow(t *testing.T) {
	del := true
	q, args := buildBatchUpsertQuery("mosavi_user.user_profile", []ProfileRow{
		{
			Pubkey: "pk1", Name: "Zhang San", NameRomaji: "zhangsan", NameGroup: "zh",
			Avatar: "a.png", About: "x", Nip05: "n", Lud16: "l",
			Gender: "g", Location: "loc", Deleted: &del,
			CreatedAt: 100, RawContent: "{}", ParseOK: true, InsertedAt: 200,
		},
	})

	// The column set contains the precomputed columns, immediately after name
	assert.Contains(t, q, "(pubkey, name, name_romaji, name_group, avatar,")
	// SET contains the precomputed columns
	assert.Contains(t, q, "name_romaji=EXCLUDED.name_romaji")
	assert.Contains(t, q, "name_group=EXCLUDED.name_group")
	// created_at guard (keep the latest per pubkey)
	assert.Contains(t, q, "WHERE EXCLUDED.created_at >= mosavi_user.user_profile.created_at")
	// 15 placeholders for a single row
	assert.Equal(t, 15, strings.Count(q, "$"))

	// Argument order
	require.Len(t, args, 15)
	assert.Equal(t, "pk1", args[0])
	assert.Equal(t, "Zhang San", args[1])
	assert.Equal(t, "zhangsan", args[2]) // name_romaji
	assert.Equal(t, "zh", args[3])       // name_group
	assert.Equal(t, "a.png", args[4])
	assert.Equal(t, true, args[10])       // deleted
	assert.Equal(t, int64(100), args[11]) // created_at
	assert.Equal(t, int64(200), args[14]) // inserted_at
}

func TestBuildBatchUpsertQuery_MultiRow_PlaceholderOffsets(t *testing.T) {
	q, args := buildBatchUpsertQuery("mosavi_user.user_profile", []ProfileRow{
		{Pubkey: "pk1", Name: "a", NameRomaji: "a", NameGroup: "en", CreatedAt: 1, InsertedAt: 2}, // Deleted nil
		{Pubkey: "pk2", Name: "b", NameRomaji: "b", NameGroup: "en", CreatedAt: 3, InsertedAt: 4},
	})

	// two rows -> 30 arguments / 30 placeholders
	require.Len(t, args, 30)
	assert.Equal(t, 30, strings.Count(q, "$"))
	// The placeholders of the second row start at $16, 15 in a row
	assert.Contains(t, q, "($16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29,$30)")

	// Deleted of the first row is nil -> the corresponding argument is nil
	assert.Nil(t, args[10])
	// The arguments of the second row start at base=15
	assert.Equal(t, "pk2", args[15])
	assert.Equal(t, "b", args[16])  // name
	assert.Equal(t, "b", args[17])  // name_romaji
	assert.Equal(t, "en", args[18]) // name_group
}

// duplicate pubkeys in the same batch: when several kind=0 events of the same pubkey in relay.event land in the same batch,
// a single INSERT ... ON CONFLICT (pubkey) with duplicate conflict keys is rejected by PG (cannot affect row a second time).
// After the entry point of buildBatchUpsertQuery deduplicates, only one row per pubkey remains and it has the latest created_at.
func TestBuildBatchUpsertQuery_DedupeSamePubkey(t *testing.T) {
	q, args := buildBatchUpsertQuery("mosavi_user.user_profile", []ProfileRow{
		{Pubkey: "pk1", Name: "old name", NameRomaji: "old", NameGroup: "zh", CreatedAt: 100, InsertedAt: 1},
		{Pubkey: "pk2", Name: "someone else", NameRomaji: "other", NameGroup: "zh", CreatedAt: 150, InsertedAt: 1},
		{Pubkey: "pk1", Name: "new name", NameRomaji: "new", NameGroup: "zh", CreatedAt: 200, InsertedAt: 1}, // newer version of pk1
	})

	// 3 rows deduplicated to 2 rows -> 30 arguments / 30 placeholders
	require.Len(t, args, 30)
	assert.Equal(t, 30, strings.Count(q, "$"))

	// Keep first-appearance order: pk1 first, pk2 after
	assert.Equal(t, "pk1", args[0])
	assert.Equal(t, "pk2", args[15])
	// What pk1 keeps is the one with the largest (latest) created_at
	assert.Equal(t, "new name", args[1])  // name
	assert.Equal(t, "new", args[2])       // name_romaji
	assert.Equal(t, int64(200), args[11]) // created_at
}

// direct test of dedupeLatestByPubkey: out of order + when created_at is equal the later one wins.
func TestDedupeLatestByPubkey(t *testing.T) {
	// Empty / single row is returned as is
	assert.Empty(t, dedupeLatestByPubkey(nil))
	single := []ProfileRow{{Pubkey: "pk1", CreatedAt: 1}}
	assert.Len(t, dedupeLatestByPubkey(single), 1)

	// Out of order: pk1 appears with created_at=200 / 100 / 200, pk2 once; the result is 2 rows, in the order pk1,pk2, and pk1 takes the latest
	out := dedupeLatestByPubkey([]ProfileRow{
		{Pubkey: "pk1", Name: "v200a", CreatedAt: 200},
		{Pubkey: "pk1", Name: "v100", CreatedAt: 100},
		{Pubkey: "pk2", Name: "b", CreatedAt: 150},
		{Pubkey: "pk1", Name: "v200b", CreatedAt: 200}, // created_at equal -> the later one wins
	})
	require.Len(t, out, 2)
	assert.Equal(t, "pk1", out[0].Pubkey)
	assert.Equal(t, int64(200), out[0].CreatedAt)
	assert.Equal(t, "v200b", out[0].Name) // when equal, take the later one
	assert.Equal(t, "pk2", out[1].Pubkey)
}
