package service

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Security: deactivating an account must verify that the event public key matches the requester (the Pubkey header after the gateway verified the signature),
// and the comparison is done before querying the relay and the wallet.

// deactivateStubs records whether the relay and the wallet service were called, and the pubkey header the wallet received.
type deactivateStubs struct {
	mu            sync.Mutex
	relayHits     int
	walletHits    int
	walletPubkeys []string
	relay         *httptest.Server
	wallet        *httptest.Server
}

func newDeactivateStubs(t *testing.T) *deactivateStubs {
	s := &deactivateStubs{}
	// relay: counts every request and rejects the handshake (QueryEventOnRelays only logs Warn and returns an empty result)
	s.relay = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.relayHits++
		s.mu.Unlock()
		w.WriteHeader(http.StatusBadRequest)
	}))
	// wallet: returns that the wallet is still active -> the service should return DeactivateWalletFirst and must not send the event
	s.wallet = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.walletHits++
		s.walletPubkeys = append(s.walletPubkeys, r.Header.Get("pubkey"))
		s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"msg":"","data":{"walletStatus":"active"}}`))
	}))
	t.Cleanup(func() {
		s.relay.Close()
		s.wallet.Close()
	})
	return s
}

func (s *deactivateStubs) service() *UserAccountDeactivateService {
	return NewUserAccountDeactivateService(config.Env{
		Relays: config.Relays{MossRelays: []string{"ws" + strings.TrimPrefix(s.relay.URL, "http")}},
		Wallet: config.Wallet{WalletBaseUrl: s.wallet.URL + "/%s"},
	}, nil)
}

// signedDeleteEvent generates the same kind 0 deleted event as the client (signed by sk).
func signedDeleteEvent(t *testing.T, sk string) (req.PostUserAccountDeactivateParams, string) {
	ev := nostr.Event{
		Kind:      0,
		Content:   `{"name":"nobody","display_name":"nobody","about":"account deleted","deleted":true}`,
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{},
	}
	require.NoError(t, ev.Sign(sk))
	return req.PostUserAccountDeactivateParams{Event: req.NostrEvent{
		ID:        ev.ID,
		Pubkey:    ev.PubKey,
		Kind:      ev.Kind,
		Content:   ev.Content,
		CreatedAt: int64(ev.CreatedAt),
		Sig:       ev.Sig,
	}}, ev.PubKey
}

func TestUserAccountDeactivate_SamePubkeyProceedsToWalletCheck(t *testing.T) {
	stubs := newDeactivateStubs(t)
	params, owner := signedDeleteEvent(t, nostr.GeneratePrivateKey())

	// Keys that differ only in case are treated as the same public key
	err := stubs.service().UserAccountDeactivate(newTestApiCtx(), params,
		map[string]string{"pubkey": strings.ToUpper(owner)})

	assert.Equal(t, xerror.DeactivateWalletFirst, err)
	assert.Equal(t, 1, stubs.relayHits, "should query relay after pubkey check passes")
	require.Equal(t, 1, stubs.walletHits, "should check wallet after pubkey check passes")
	assert.True(t, strings.EqualFold(owner, stubs.walletPubkeys[0]), "wallet must be checked for the event owner")
}

func TestUserAccountDeactivate_DifferentPubkeyRejected(t *testing.T) {
	stubs := newDeactivateStubs(t)
	params, _ := signedDeleteEvent(t, nostr.GeneratePrivateKey())
	attacker, err := nostr.GetPublicKey(nostr.GeneratePrivateKey())
	require.NoError(t, err)

	err = stubs.service().UserAccountDeactivate(newTestApiCtx(), params,
		map[string]string{"pubkey": attacker})

	assert.ErrorIs(t, err, xerror.DeleteUserFailed)
	assert.Zero(t, stubs.relayHits, "must not query relay")
	assert.Zero(t, stubs.walletHits, "must not call wallet")
}

func TestUserAccountDeactivate_MissingRequesterRejected(t *testing.T) {
	stubs := newDeactivateStubs(t)
	params, _ := signedDeleteEvent(t, nostr.GeneratePrivateKey())

	for desc, headers := range map[string]map[string]string{
		"pubkey header missing": {"User-Agent": "test"},
		"pubkey header empty":   {"pubkey": "  "},
	} {
		t.Run(desc, func(t *testing.T) {
			err := stubs.service().UserAccountDeactivate(newTestApiCtx(), params, headers)
			assert.ErrorIs(t, err, xerror.DeleteUserFailed)
		})
	}
	assert.Zero(t, stubs.relayHits, "must not query relay")
	assert.Zero(t, stubs.walletHits, "must not call wallet")
}

func TestIsSamePubkey(t *testing.T) {
	assert.True(t, isSamePubkey("ABCdef", " abcDEF "))
	assert.False(t, isSamePubkey("abc", "abd"))
	assert.False(t, isSamePubkey("", ""))
	assert.False(t, isSamePubkey("abc", ""))
}
