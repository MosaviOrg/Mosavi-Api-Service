package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// unit test of the presence-aware parsing of parseUpdateProfileContent.
// Test cases CASE-001/003/004 (field mapping, name required, parse failure).

// TC-PARSE-1: name is required - missing / empty string / non-string -> error.
func TestParseUpdateProfileContent_NameRequired(t *testing.T) {
	cases := map[string]string{
		"name missing":      `{"about":"x"}`,
		"name empty string": `{"name":""}`,
		"name not a string": `{"name":123}`,
	}
	for desc, content := range cases {
		t.Run(desc, func(t *testing.T) {
			_, err := parseUpdateProfileContent(content)
			assert.Error(t, err, desc)
		})
	}
}

// TC-PARSE-2: optional fields that do not appear -> nil pointers (skipped by upsert, keeping the original value).
func TestParseUpdateProfileContent_AbsentOptionalNil(t *testing.T) {
	got, err := parseUpdateProfileContent(`{"name":"alice"}`)
	require.NoError(t, err)
	assert.Equal(t, "alice", got.Name)
	assert.Nil(t, got.Avatar)
	assert.Nil(t, got.About)
	assert.Nil(t, got.Nip05)
	assert.Nil(t, got.Lud16)
	assert.Nil(t, got.Gender)
	assert.Nil(t, got.Location)
	assert.Nil(t, got.Deleted)
}

// TC-PARSE-3: fields that appear return their values; picture -> avatar mapping; an empty string means explicit clear.
func TestParseUpdateProfileContent_PresentFields(t *testing.T) {
	got, err := parseUpdateProfileContent(`{"name":"alice","picture":"https://x/a.png","about":"","nip05":"a@example.com"}`)
	require.NoError(t, err)
	require.NotNil(t, got.Avatar)
	assert.Equal(t, "https://x/a.png", *got.Avatar) // picture → avatar
	require.NotNil(t, got.About)
	assert.Equal(t, "", *got.About) // explicit empty string
	require.NotNil(t, got.Nip05)
	assert.Equal(t, "a@example.com", *got.Nip05)
	assert.Nil(t, got.Lud16) // did not appear
}

// TC-PARSE-3b: non-string optional values -> nil (treated as not appearing, to avoid overwriting by mistake).
func TestParseUpdateProfileContent_NonStringOptionalNil(t *testing.T) {
	got, err := parseUpdateProfileContent(`{"name":"alice","picture":123}`)
	require.NoError(t, err)
	assert.Nil(t, got.Avatar, "a non-string picture should be treated as not appearing")
}

// TC-PARSE-4: deleted passes through true/false, and missing is nil.
func TestParseUpdateProfileContent_Deleted(t *testing.T) {
	gotTrue, err := parseUpdateProfileContent(`{"name":"a","deleted":true}`)
	require.NoError(t, err)
	require.NotNil(t, gotTrue.Deleted)
	assert.True(t, *gotTrue.Deleted)

	gotFalse, err := parseUpdateProfileContent(`{"name":"a","deleted":false}`)
	require.NoError(t, err)
	require.NotNil(t, gotFalse.Deleted)
	assert.False(t, *gotFalse.Deleted)

	gotAbsent, err := parseUpdateProfileContent(`{"name":"a"}`)
	require.NoError(t, err)
	assert.Nil(t, gotAbsent.Deleted)
}

// TC-PARSE-5: content is invalid JSON -> error.
func TestParseUpdateProfileContent_InvalidJSON(t *testing.T) {
	_, err := parseUpdateProfileContent(`not-json`)
	assert.Error(t, err)
}
