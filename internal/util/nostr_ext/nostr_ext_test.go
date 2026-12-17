package nostr_ext

import (
	"testing"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/constant"
	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/require"
)

// signedDeletionEvent signs a kind-0 "account deleted" event with a key generated for this test run.
func signedDeletionEvent(t *testing.T, tags nostr.Tags) nostr.Event {
	t.Helper()
	sk := nostr.GeneratePrivateKey()
	ev := nostr.Event{
		CreatedAt: nostr.Timestamp(1700000000),
		Kind:      constant.Kind0,
		Tags:      tags,
		Content:   `{"name":"nobody","about":"account deleted","deleted":true,"createdAt":0,"display_name":"nobody"}`,
	}
	require.NoError(t, ev.Sign(sk))
	return ev
}

func toReq(ev nostr.Event) req.NostrEvent {
	tags := make([][]string, 0, len(ev.Tags))
	for _, tag := range ev.Tags {
		tags = append(tags, tag)
	}
	return req.NostrEvent{
		ID:        ev.ID,
		Pubkey:    ev.PubKey,
		CreatedAt: int64(ev.CreatedAt),
		Kind:      ev.Kind,
		Tags:      tags,
		Content:   ev.Content,
		Sig:       ev.Sig,
	}
}

// The deactivation event is rebuilt field by field from the request; a tag-less event keeps its id and a valid signature.
func TestBuildUserAccountDeactivateEvent(t *testing.T) {
	ev := signedDeletionEvent(t, nostr.Tags{})

	got, err := BuildUserAccountDeactivateEvent(apicontext.New(), config.Env{}, toReq(ev))
	require.NoError(t, err)
	require.Equal(t, constant.Kind0, got.Kind)
	require.Equal(t, ev.ID, got.GetID())
	ok, err := got.CheckSignature()
	require.NoError(t, err)
	require.True(t, ok)
}

// BuildEvent keeps the tags, so the signature of an event with tags still verifies.
func TestBuildEventKeepsTags(t *testing.T) {
	ev := signedDeletionEvent(t, nostr.Tags{{"d", "profile"}})

	got := BuildEvent(toReq(ev))
	require.Equal(t, ev.ID, got.GetID())
	ok, err := got.CheckSignature()
	require.NoError(t, err)
	require.True(t, ok)
}
