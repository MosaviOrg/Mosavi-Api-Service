package repo

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// unit test of the SQL construction of the buildUpsertProfileQuery dynamic column-set upsert.
// Test case CASE-001 (fields that do not appear stay out of SET, keeping the original value).

const testTable = "mosavi_user.user_profile"

func strptr(s string) *string { return &s }
func boolptr(b bool) *bool    { return &b }

// TC-SQL-1: only name (all optional fields nil) -> the column set contains only the required columns, and SET contains no optional columns.
func TestBuildUpsertProfileQuery_OnlyRequired(t *testing.T) {
	q, args := buildUpsertProfileQuery(testTable, ProfileUpsert{
		Pubkey:     "pk1",
		Name:       "alice",
		NameRomaji: "alice", // precomputed from name, always in the column set
		NameGroup:  "en",
		CreatedAt:  100,
		RawContent: `{"name":"alice"}`,
		ParseOK:    true,
		InsertedAt: 200,
	})

	// Column set = required columns (including name_romaji/name_group), no optional columns
	assert.Contains(t, q, "INSERT INTO mosavi_user.user_profile (pubkey,name,name_romaji,name_group,created_at,raw_content,parse_ok,inserted_at)")
	// Optional fields that do not appear stay out of SET (keeping the original value)
	for _, col := range []string{"avatar", "about", "nip05", "lud16", "gender", "location", "deleted"} {
		assert.NotContainsf(t, q, col+"=EXCLUDED."+col, "field %s that did not appear should not enter SET", col)
	}
	// pubkey does not enter SET
	assert.NotContains(t, q, "pubkey=EXCLUDED.pubkey")
	// Required columns enter SET (including the precomputed columns)
	assert.Contains(t, q, "name=EXCLUDED.name")
	assert.Contains(t, q, "name_romaji=EXCLUDED.name_romaji")
	assert.Contains(t, q, "name_group=EXCLUDED.name_group")
	// created_at guard
	assert.Contains(t, q, "WHERE EXCLUDED.created_at >= mosavi_user.user_profile.created_at")

	// Argument order: pubkey,name,name_romaji,name_group,created_at,raw_content,parse_ok,inserted_at
	require.Len(t, args, 8)
	assert.Equal(t, "pk1", args[0])
	assert.Equal(t, "alice", args[1])
	assert.Equal(t, "alice", args[2])
	assert.Equal(t, "en", args[3])
	assert.Equal(t, int64(100), args[4])
	assert.Equal(t, `{"name":"alice"}`, args[5])
	assert.Equal(t, true, args[6])
	assert.Equal(t, int64(200), args[7])
}

// TC-SQL-2: some optional fields appear (avatar + deleted) -> only they enter the column set and SET, the others do not.
func TestBuildUpsertProfileQuery_PartialOptional(t *testing.T) {
	q, args := buildUpsertProfileQuery(testTable, ProfileUpsert{
		Pubkey:     "pk2",
		Name:       "bob",
		NameRomaji: "bob", // precomputed from name, always in the column set
		NameGroup:  "en",
		Avatar:     strptr("https://x/a.png"),
		Deleted:    boolptr(true),
		CreatedAt:  300,
		RawContent: "{}",
		ParseOK:    true,
		InsertedAt: 400,
	})

	// Optional columns that appear enter the column set and SET
	assert.Contains(t, q, "avatar")
	assert.Contains(t, q, "deleted")
	assert.Contains(t, q, "avatar=EXCLUDED.avatar")
	assert.Contains(t, q, "deleted=EXCLUDED.deleted")
	// The precomputed columns always enter SET
	assert.Contains(t, q, "name_romaji=EXCLUDED.name_romaji")
	assert.Contains(t, q, "name_group=EXCLUDED.name_group")
	// Optional columns that do not appear stay out of SET
	for _, col := range []string{"about", "nip05", "lud16", "gender", "location"} {
		assert.NotContainsf(t, q, col+"=EXCLUDED."+col, "field %s that did not appear should not enter SET", col)
	}
	// pubkey is not in SET, the guard is present
	assert.NotContains(t, q, "pubkey=EXCLUDED.pubkey")
	assert.Contains(t, q, "WHERE EXCLUDED.created_at >= mosavi_user.user_profile.created_at")

	// Column-set order: pubkey,name,name_romaji,name_group,avatar,deleted,created_at,raw_content,parse_ok,inserted_at
	require.Len(t, args, 10)
	assert.Equal(t, "pk2", args[0])
	assert.Equal(t, "bob", args[1])
	assert.Equal(t, "bob", args[2])
	assert.Equal(t, "en", args[3])
	assert.Equal(t, "https://x/a.png", args[4])
	assert.Equal(t, true, args[5])
	assert.Equal(t, int64(300), args[6])

	// The number of placeholders matches the number of columns
	assert.Equal(t, 10, strings.Count(q, "$"))
}

// TC-SQL-3: an explicit empty string (about="") must enter the column set and SET (the column is explicitly cleared, which differs from not appearing).
func TestBuildUpsertProfileQuery_ExplicitEmptyString(t *testing.T) {
	q, _ := buildUpsertProfileQuery(testTable, ProfileUpsert{
		Pubkey: "pk3",
		Name:   "carol",
		About:  strptr(""), // explicit clear
	})
	assert.Contains(t, q, "about=EXCLUDED.about")
}
