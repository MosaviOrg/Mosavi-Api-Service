package service

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Security: before POST /api/v1/ephemeral writes, it must verify that the requester (the Pubkey header after the gateway verified the signature) is a participant of the conversation.

const (
	pkAlice = "1111111111111111111111111111111111111111111111111111111111111111"
	pkBob   = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	pkEve   = "2222222222222222222222222222222222222222222222222222222222222222"
)

type fakeEphemeralStore struct {
	writes      int
	groupExists bool
	groupErr    error
	// rows are the stored configurations, keyed by type + "/" + chatId; reads counts QueryConfig and
	// QueryGroupBurnAfterRead calls
	rows  map[string]*res.EphemeralConfig
	reads int
}

func (f *fakeEphemeralStore) QueryConfig(_ *apicontext.ApiContext, chatType, chatId string) (*res.EphemeralConfig, error) {
	f.reads++
	if row, ok := f.rows[chatType+"/"+chatId]; ok {
		return row, nil
	}
	return nil, &ent.NotFoundError{}
}

func (f *fakeEphemeralStore) CreateOrUpdateConfig(_ *apicontext.ApiContext, chatType, chatId string, enabled bool, ttlSecs int64) (*res.EphemeralConfig, error) {
	f.writes++
	return &res.EphemeralConfig{Type: chatType, ChatId: chatId, Enabled: enabled, TTLSecs: ttlSecs}, nil
}

func (f *fakeEphemeralStore) QueryGroupBurnAfterRead(_ *apicontext.ApiContext, groupID string) (*res.EphemeralConfig, error) {
	f.reads++
	return nil, errors.New("record not found")
}

func (f *fakeEphemeralStore) GroupExistsInMosaviGroups(_ *apicontext.ApiContext, groupID string) (bool, error) {
	return f.groupExists, f.groupErr
}

type fakeOwnerChecker struct {
	owners map[string]string // groupID -> owner pubkey
	err    error
	calls  int
}

func (f *fakeOwnerChecker) IsGroupOwner(_ *apicontext.ApiContext, groupID, pubkey string) (bool, error) {
	f.calls++
	return f.owners[groupID] == pubkey, f.err
}

// clientDigest is an independent implementation of the client formula (Android Sha256Utils.digestPubkeys / RN digestPubkeys)
func clientDigest(a, b string) string {
	s := a + b
	if a > b {
		s = b + a
	}
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func newEphemeralSvc(store *fakeEphemeralStore, owners *fakeOwnerChecker) *ChatEphemeralConfigService {
	return &ChatEphemeralConfigService{chatEphemeralConfigRepo: store, groupOwners: owners}
}

func ctxWithPubkey(pk string) *apicontext.ApiContext {
	return ctxWithPubkeyVersion(pk, "")
}

// ctxWithPubkeyVersion version corresponds to the Version/ of the User-Agent (empty string = not carried)
func ctxWithPubkeyVersion(pk, version string) *apicontext.ApiContext {
	ctx := apicontext.New()
	ctx.Pubkey = pk
	ctx.UserAgent.Version = version
	return ctx
}

// uaVersions are User-Agent Version/ values a client may send: current, newer, older, missing and malformed.
// The DM check must give the same answer for all of them.
var uaVersions = []string{"2.0.0", "10.0", "1.9.2", "1.0.0", "0.1", "", "2.0.0-beta", "abc", "v2.0.0", "2..0"}

func TestSetEphemeral_PubkeyHeaderRequired(t *testing.T) {
	for _, pk := range []string{"", "abc", strings.Repeat("z", 64), pkAlice + "00"} {
		store := &fakeEphemeralStore{}
		_, err := newEphemeralSvc(store, &fakeOwnerChecker{}).SetChatEphemeralConfig(ctxWithPubkey(pk), &req.EphemeralConfig{
			Type: "dm", ChatId: clientDigest(pkAlice, pkBob), TTLSecs: 60, PeerPubkey: pkBob,
		})
		assert.ErrorIs(t, err, xerror.InvalidRequestHeaderError, "pubkey=%q", pk)
		assert.Equal(t, 0, store.writes)
	}
}

func TestSetEphemeral_DM(t *testing.T) {
	chatId := clientDigest(pkAlice, pkBob)
	unsorted := func() string { s := sha256.Sum256([]byte(pkBob + pkAlice)); return hex.EncodeToString(s[:]) }()
	cases := []struct {
		name    string
		caller  string
		peer    string
		chatId  string
		wantErr error
	}{
		{"participant ok", pkAlice, pkBob, chatId, nil},
		{"other participant, order independent", pkBob, pkAlice, chatId, nil},
		{"uppercase pubkeys and chatId", strings.ToUpper(pkBob), strings.ToUpper(pkAlice), strings.ToUpper(chatId), nil},
		{"self chat sha256(a+a)", pkAlice, pkAlice, clientDigest(pkAlice, pkAlice), nil},
		{"missing peer", pkAlice, "", chatId, xerror.EphemeralPeerPubkeyRequired},
		{"blank peer", pkAlice, "   ", chatId, xerror.EphemeralPeerPubkeyRequired},
		{"third party without peer cannot write another pair's chat", pkEve, "", chatId, xerror.EphemeralPeerPubkeyRequired},
		{"invalid peer", pkAlice, "not-hex", chatId, xerror.EphemeralPeerPubkeyRequired},
		{"third party with real peer", pkEve, pkBob, chatId, xerror.EphemeralChatForbidden},
		{"chatId of other pair", pkAlice, pkEve, chatId, xerror.EphemeralChatForbidden},
		{"unsorted concat is not accepted", pkBob, pkAlice, unsorted, xerror.EphemeralChatForbidden},
	}
	for _, tc := range cases {
		// The client version (User-Agent Version/) plays no part: every version, including missing and malformed ones,
		// gets the same strict answer.
		for _, version := range uaVersions {
			t.Run(tc.name+"/version="+version, func(t *testing.T) {
				store := &fakeEphemeralStore{}
				got, err := newEphemeralSvc(store, &fakeOwnerChecker{}).SetChatEphemeralConfig(ctxWithPubkeyVersion(tc.caller, version), &req.EphemeralConfig{
					Type: "dm", ChatId: tc.chatId, TTLSecs: 60, PeerPubkey: tc.peer,
				})
				if tc.wantErr != nil {
					assert.ErrorIs(t, err, tc.wantErr)
					assert.Equal(t, 0, store.writes)
					return
				}
				require.NoError(t, err)
				assert.Equal(t, 1, store.writes)
				assert.True(t, got.Enabled)
			})
		}
	}
}

func TestSetEphemeral_Group(t *testing.T) {
	const gid = "group-1"
	cases := []struct {
		name       string
		caller     string
		exists     bool
		existsErr  error
		ownerErr   error
		wantErr    error
		wantOwnerQ int
	}{
		{"legacy group owner", pkAlice, false, nil, nil, nil, 1},
		{"legacy group owner, uppercase header", strings.ToUpper(pkAlice), false, nil, nil, nil, 1},
		{"legacy group non-owner (member/admin/outsider)", pkEve, false, nil, nil, xerror.EphemeralChatForbidden, 1},
		{"migrated group rejected", pkAlice, true, nil, nil, xerror.EphemeralGroupManagedByGS, 0},
		{"mosavi-groups query error fails closed", pkAlice, false, errors.New("db down"), nil, xerror.InternalServerError, 0},
		{"mosavi-groups client missing fails closed", pkAlice, false, errors.New("mosavi group db client is not initialized"), nil, xerror.InternalServerError, 0},
		{"owner query error fails closed", pkAlice, false, nil, errors.New("db down"), xerror.QueryAdminKeysFailure, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeEphemeralStore{groupExists: tc.exists, groupErr: tc.existsErr}
			owners := &fakeOwnerChecker{owners: map[string]string{gid: pkAlice}, err: tc.ownerErr}
			_, err := newEphemeralSvc(store, owners).SetChatEphemeralConfig(ctxWithPubkey(tc.caller), &req.EphemeralConfig{
				Type: "group", ChatId: gid, TTLSecs: 0,
			})
			assert.Equal(t, tc.wantOwnerQ, owners.calls)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				assert.Equal(t, 0, store.writes)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, 1, store.writes)
		})
	}
}

func TestSetEphemeral_GroupOwnerCheckerMissingFailsClosed(t *testing.T) {
	store := &fakeEphemeralStore{}
	svc := &ChatEphemeralConfigService{chatEphemeralConfigRepo: store}
	_, err := svc.SetChatEphemeralConfig(ctxWithPubkey(pkAlice), &req.EphemeralConfig{Type: "group", ChatId: "group-1", TTLSecs: 60})
	assert.ErrorIs(t, err, xerror.InternalServerError)
	assert.Equal(t, 0, store.writes)
}

func TestDmChatId_MatchesClientFormula(t *testing.T) {
	assert.Equal(t, clientDigest(pkAlice, pkBob), dmChatId(pkBob, pkAlice))
	assert.Equal(t, clientDigest(pkAlice, pkBob), dmChatId(strings.ToUpper(pkAlice), pkBob))
	assert.Equal(t, clientDigest(pkAlice, pkAlice), dmChatId(pkAlice, pkAlice))
}

// A request as it arrives from the gateway: the client version would come from the User-Agent header. A third party that
// sends an old, missing or malformed version and no peerPubkey cannot change the setting of another pair's direct chat.
func TestSetEphemeral_DMThirdPartyWithOldUserAgentRejected(t *testing.T) {
	gin.SetMode(gin.TestMode)
	chatId := clientDigest(pkAlice, pkBob)
	for _, ua := range []string{
		"Version/1.0.0 Build/100 OS/ios OSVersion/17.0 Device/iPhone12,1",
		"Version/1.9.2 Build/900 OS/android",
		"Version/abc OS/ios",
		"Build/100 OS/ios",
		"",
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/ephemeral", nil)
		c.Request.Header.Set("Pubkey", pkEve)
		if ua != "" {
			c.Request.Header.Set("User-Agent", ua)
		}
		store := &fakeEphemeralStore{}
		_, err := newEphemeralSvc(store, &fakeOwnerChecker{}).SetChatEphemeralConfig(apicontext.NewApiContext(c), &req.EphemeralConfig{
			Type: "dm", ChatId: chatId, TTLSecs: 60,
		})
		assert.ErrorIs(t, err, xerror.EphemeralPeerPubkeyRequired, "ua=%q", ua)
		assert.Equal(t, 0, store.writes, "ua=%q", ua)
	}
}

// GET /api/v1/ephemeral/:type/:chat_id: only participants (and trusted services) read a configuration; anyone else gets
// the same answer as a conversation without one.

type fakeMemberLister struct {
	members map[string][]string // groupID -> members
	err     error
	calls   int
}

func (f *fakeMemberLister) QueryGroupMembersByGroupID(_ *apicontext.ApiContext, groupID string) ([]string, error) {
	f.calls++
	return f.members[groupID], f.err
}

func newEphemeralReadSvc(store *fakeEphemeralStore, members *fakeMemberLister) *ChatEphemeralConfigService {
	return &ChatEphemeralConfigService{
		chatEphemeralConfigRepo: store,
		groupMembers:            members,
		isTrustedService:        func(pk string) bool { return strings.EqualFold(pk, pkService) },
	}
}

func TestGetEphemeral_DM(t *testing.T) {
	chatAB := clientDigest(pkAlice, pkBob)
	chatAE := clientDigest(pkAlice, pkEve) // a chat of Alice without a configuration
	rows := map[string]*res.EphemeralConfig{"dm/" + chatAB: {Type: "dm", ChatId: chatAB, Enabled: true, TTLSecs: 300}}
	cases := []struct {
		name    string
		caller  string
		peer    string
		chatId  string
		wantErr error
	}{
		{"participant", pkAlice, pkBob, chatAB, nil},
		{"other participant", pkBob, pkAlice, chatAB, nil},
		{"uppercase pubkeys", strings.ToUpper(pkBob), strings.ToUpper(pkAlice), chatAB, nil},
		{"trusted service needs no peer", pkService, "", chatAB, nil},
		{"third party naming a real participant", pkEve, pkBob, chatAB, xerror.EphemeralConfigNotFound},
		{"third party naming itself", pkEve, pkEve, chatAB, xerror.EphemeralConfigNotFound},
		{"participant of a chat without configuration", pkAlice, pkEve, chatAE, xerror.EphemeralConfigNotFound},
		{"missing peer", pkEve, "", chatAB, xerror.EphemeralPeerPubkeyRequired},
		{"invalid peer", pkAlice, "not-hex", chatAB, xerror.EphemeralPeerPubkeyRequired},
		{"missing Pubkey header", "", pkBob, chatAB, xerror.InvalidRequestHeaderError},
		{"malformed Pubkey header", "abc", pkBob, chatAB, xerror.InvalidRequestHeaderError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeEphemeralStore{rows: rows}
			got, err := newEphemeralReadSvc(store, &fakeMemberLister{}).GetChatEphemeralConfig(ctxWithPubkey(tc.caller), "dm", tc.chatId, tc.peer)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, int64(300), got.TTLSecs)
			assert.True(t, got.Enabled)
		})
	}
}

// A non-participant must not even cause a read: the answer cannot depend on what is stored
func TestGetEphemeral_DMThirdPartyDoesNotReadStore(t *testing.T) {
	chatAB := clientDigest(pkAlice, pkBob)
	store := &fakeEphemeralStore{rows: map[string]*res.EphemeralConfig{"dm/" + chatAB: {Type: "dm", ChatId: chatAB, Enabled: true, TTLSecs: 300}}}
	_, err := newEphemeralReadSvc(store, &fakeMemberLister{}).GetChatEphemeralConfig(ctxWithPubkey(pkEve), "dm", chatAB, pkBob)
	assert.ErrorIs(t, err, xerror.EphemeralConfigNotFound)
	assert.Equal(t, 0, store.reads)
}

func TestGetEphemeral_Group(t *testing.T) {
	const gid, gidNoConfig = "group-1", "group-2"
	rows := map[string]*res.EphemeralConfig{"group/" + gid: {Type: "group", ChatId: gid, Enabled: true, TTLSecs: 60}}
	members := map[string][]string{gid: {pkAlice, pkBob}, gidNoConfig: {pkAlice}}
	cases := []struct {
		name      string
		caller    string
		groupID   string
		listErr   error
		wantErr   error
		wantReads bool
	}{
		{"member", pkAlice, gid, nil, nil, true},
		{"member, uppercase header", strings.ToUpper(pkBob), gid, nil, nil, true},
		{"trusted service", pkService, gid, nil, nil, true},
		{"non-member", pkEve, gid, nil, xerror.EphemeralConfigNotFound, false},
		{"non-member of an unknown group", pkEve, "group-unknown", nil, xerror.EphemeralConfigNotFound, false},
		{"member of a group without configuration", pkAlice, gidNoConfig, nil, xerror.EphemeralConfigNotFound, true},
		{"membership query error fails closed", pkAlice, gid, errors.New("db down"), xerror.QueryGroupMembershipFailure, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeEphemeralStore{rows: rows}
			lister := &fakeMemberLister{members: members, err: tc.listErr}
			got, err := newEphemeralReadSvc(store, lister).GetChatEphemeralConfig(ctxWithPubkey(tc.caller), "group", tc.groupID, "")
			assert.Equal(t, tc.wantReads, store.reads > 0)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, int64(60), got.TTLSecs)
		})
	}
}

func TestGetEphemeral_GroupMemberListerMissingFailsClosed(t *testing.T) {
	store := &fakeEphemeralStore{rows: map[string]*res.EphemeralConfig{"group/g": {Type: "group", ChatId: "g", Enabled: true, TTLSecs: 60}}}
	svc := &ChatEphemeralConfigService{chatEphemeralConfigRepo: store}
	_, err := svc.GetChatEphemeralConfig(ctxWithPubkey(pkAlice), "group", "g", "")
	assert.ErrorIs(t, err, xerror.InternalServerError)
	assert.Equal(t, 0, store.reads)
}
