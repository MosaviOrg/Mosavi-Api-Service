package service

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/constant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Caller checks of the legacy group endpoints and the join rate limit

const (
	pkService  = "fdc896ca7fc17db4b4f4e2ea963b40260ae9498149d6a5dcbdacc0b3bfc7c602"
	pkExtraSvc = "16111fe03a1b1301f59ebcb5afdf3505a577d16849ef8de1787f5691041ff1dd"
)

func authzEnv() config.Env {
	var e config.Env
	e.Relays.MossApiRequestPubkey = pkService
	e.Basic.TrustedServicePubkeys = []string{" " + pkExtraSvc + " ", ""}
	return e
}

type fakeGroupMembersRepo struct {
	members    []string
	err        error
	dissolved  bool
	queryCalls int
}

func (f *fakeGroupMembersRepo) IsGroupDisbanded(_ *apicontext.ApiContext, _ string) (bool, error) {
	return f.dissolved, nil
}

func (f *fakeGroupMembersRepo) QueryGroupMembersByGroupID(_ *apicontext.ApiContext, _ string) ([]string, error) {
	f.queryCalls++
	return f.members, f.err
}

func TestIsTrustedServicePubkey(t *testing.T) {
	e := authzEnv()
	assert.True(t, e.IsTrustedServicePubkey(pkService))
	assert.True(t, e.IsTrustedServicePubkey(strings.ToUpper(pkService)))
	assert.True(t, e.IsTrustedServicePubkey(pkExtraSvc))
	assert.False(t, e.IsTrustedServicePubkey(pkAlice))
	assert.False(t, e.IsTrustedServicePubkey(""))
	assert.False(t, e.IsTrustedServicePubkey("   "))

	// With no service key configured nobody is a trusted service (an empty string does not match an empty configuration)
	assert.False(t, config.Env{}.IsTrustedServicePubkey(""))
	assert.False(t, config.Env{}.IsTrustedServicePubkey(pkService))
}

func TestGetGroupMembersForCaller(t *testing.T) {
	cases := []struct {
		name      string
		caller    string
		repo      *fakeGroupMembersRepo
		wantErr   error
		wantCount int
	}{
		{"member ok", pkAlice, &fakeGroupMembersRepo{members: []string{pkAlice, pkBob}}, nil, 2},
		{"member ok, case insensitive", strings.ToUpper(pkBob), &fakeGroupMembersRepo{members: []string{pkAlice, pkBob}}, nil, 2},
		{"non-member forbidden", pkEve, &fakeGroupMembersRepo{members: []string{pkAlice, pkBob}}, xerror.GroupQueryForbidden, 0},
		{"non-member of empty group forbidden (no existence probe)", pkEve, &fakeGroupMembersRepo{}, xerror.GroupQueryForbidden, 0},
		{"non-member of dissolved group forbidden", pkEve, &fakeGroupMembersRepo{members: []string{pkAlice}, dissolved: true}, xerror.GroupQueryForbidden, 0},
		{"member of dissolved group gets empty list", pkAlice, &fakeGroupMembersRepo{members: []string{pkAlice}, dissolved: true}, nil, 0},
		{"repo error", pkAlice, &fakeGroupMembersRepo{err: errors.New("db down")}, xerror.QueryGroupMembershipFailure, 0},
		{"trusted service (relays key) bypasses membership", pkService, &fakeGroupMembersRepo{members: []string{pkAlice}}, nil, 1},
		{"trusted service (extra key) bypasses membership", pkExtraSvc, &fakeGroupMembersRepo{members: []string{pkAlice}}, nil, 1},
		{"trusted service, empty group keeps old 404", pkService, &fakeGroupMembersRepo{}, xerror.NoMembersFound, 0},
		{"missing header", "", &fakeGroupMembersRepo{members: []string{pkAlice}}, xerror.InvalidRequestHeaderError, 0},
		{"malformed header", "zz", &fakeGroupMembersRepo{members: []string{"zz"}}, xerror.InvalidRequestHeaderError, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &GetGroupMembersService{groupBotRepo: tc.repo, env: authzEnv()}
			members, _, err := svc.GetGroupMembersForCaller(ctxWithPubkey(tc.caller), "g1", tc.caller)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, members)
				return
			}
			require.NoError(t, err)
			assert.Len(t, members, tc.wantCount)
		})
	}
}

type fakeUserGroupsRepo struct {
	groups  []string
	queried []string
}

func (f *fakeUserGroupsRepo) QueryGroupIDsByMemberPubkey(_ *apicontext.ApiContext, pk string) ([]string, error) {
	f.queried = append(f.queried, pk)
	return f.groups, nil
}

func TestGetUserGroupIDsForCaller(t *testing.T) {
	cases := []struct {
		name    string
		caller  string
		target  string
		wantErr error
	}{
		{"self ok", pkAlice, pkAlice, nil},
		{"self ok, case insensitive", strings.ToUpper(pkAlice), pkAlice, nil},
		{"other forbidden", pkEve, pkAlice, xerror.GroupQueryForbidden},
		{"trusted service may query others", pkService, pkAlice, nil},
		{"extra trusted service may query others", pkExtraSvc, pkAlice, nil},
		{"missing header", "", pkAlice, xerror.InvalidRequestHeaderError},
		{"malformed header equal to target", "abc", "abc", xerror.InvalidRequestHeaderError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeUserGroupsRepo{groups: []string{"g1"}}
			svc := &GetUserGroupIDsService{groupBotRepo: repo, env: authzEnv()}
			ids, _, err := svc.GetUserGroupIDsForCaller(ctxWithPubkey(tc.caller), tc.target, tc.caller)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				assert.Empty(t, repo.queried, "must not query when rejected")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, []string{"g1"}, ids)
			assert.Equal(t, []string{tc.target}, repo.queried)
		})
	}
}

func TestValidateJoinQRCodeCreatedAt(t *testing.T) {
	now := int64(1_800_000_000)
	ttl := constant.JoinQRCodeTTLSeconds
	skew := constant.JoinQRCodeMaxFutureSkewSeconds
	cases := []struct {
		name      string
		createdAt int64
		ok        bool
	}{
		{"just created", now, true},
		{"6 days old", now - 6*24*3600, true},
		{"exactly 7 days", now - ttl, true},
		{"7 days + 1s", now - ttl - 1, false},
		{"slightly in future (clock skew)", now + skew, true},
		{"beyond allowed skew", now + skew + 1, false},
		{"far future (never expiring QR)", now + 100*365*24*3600, false},
		{"zero", 0, false},
		{"negative", -1, false},
	}
	for _, tc := range cases {
		err := validateJoinQRCodeCreatedAt(tc.createdAt, now)
		if tc.ok {
			assert.NoError(t, err, tc.name)
		} else {
			assert.ErrorIs(t, err, xerror.JoinGroupTimeError, tc.name)
		}
	}
}

// fakeDistinctCounter is an in-memory distinctSetCounter with the same semantics as redisDistinctCounter
type fakeDistinctCounter struct {
	sets map[string]map[string]bool
	err  error
	keys []string
}

func (f *fakeDistinctCounter) AllowDistinct(key, member string, limit int, _ time.Duration) (bool, error) {
	f.keys = append(f.keys, key)
	if f.err != nil {
		return true, f.err
	}
	if f.sets == nil {
		f.sets = map[string]map[string]bool{}
	}
	s := f.sets[key]
	if s == nil {
		s = map[string]bool{}
		f.sets[key] = s
	}
	if s[member] {
		return true, nil
	}
	if len(s)+1 > limit {
		return false, nil
	}
	s[member] = true
	return true, nil
}

func newTestGuard(c *fakeDistinctCounter, basic config.Basic, now time.Time) *JoinRateGuard {
	return &JoinRateGuard{counter: c, basic: basic, now: func() time.Time { return now }}
}

func TestJoinRateGuard(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	ctx := ctxWithPubkey(pkAlice)

	t.Run("default limit 10 distinct groups per hour", func(t *testing.T) {
		g := newTestGuard(&fakeDistinctCounter{}, config.Basic{}, now)
		for i := 0; i < constant.DefaultJoinRatePerPubkeyHourly; i++ {
			require.NoError(t, g.Check(ctx, "g"+string(rune('a'+i)), pkAlice))
		}
		assert.ErrorIs(t, g.Check(ctx, "g-over", pkAlice), xerror.JoinGroupRateLimitError)
		// A group already counted can be retried
		assert.NoError(t, g.Check(ctx, "ga", pkAlice))
		// Other pubkeys are not affected
		assert.NoError(t, g.Check(ctx, "g-over", pkBob))
	})

	t.Run("same group retried many times never limited", func(t *testing.T) {
		g := newTestGuard(&fakeDistinctCounter{}, config.Basic{JoinRateLimitPerPubkeyHourly: 1}, now)
		for i := 0; i < 50; i++ {
			require.NoError(t, g.Check(ctx, "g1", pkAlice))
		}
		assert.ErrorIs(t, g.Check(ctx, "g2", pkAlice), xerror.JoinGroupRateLimitError)
	})

	t.Run("new hour bucket resets", func(t *testing.T) {
		c := &fakeDistinctCounter{}
		g := newTestGuard(c, config.Basic{JoinRateLimitPerPubkeyHourly: 1}, now)
		require.NoError(t, g.Check(ctx, "g1", pkAlice))
		assert.ErrorIs(t, g.Check(ctx, "g2", pkAlice), xerror.JoinGroupRateLimitError)
		g.now = func() time.Time { return now.Add(time.Hour) }
		assert.NoError(t, g.Check(ctx, "g2", pkAlice))
		assert.True(t, strings.HasPrefix(c.keys[0], constant.RedisJoinRatePubkeyPrefix+pkAlice+":"))
		assert.NotEqual(t, c.keys[0], c.keys[len(c.keys)-1])
	})

	t.Run("disabled", func(t *testing.T) {
		c := &fakeDistinctCounter{}
		g := newTestGuard(c, config.Basic{JoinRateLimitDisabled: true, JoinRateLimitPerPubkeyHourly: 1}, now)
		for i := 0; i < 5; i++ {
			assert.NoError(t, g.Check(ctx, "g"+string(rune('a'+i)), pkAlice))
		}
		assert.Empty(t, c.keys)
	})

	t.Run("negative limit = unlimited", func(t *testing.T) {
		g := newTestGuard(&fakeDistinctCounter{}, config.Basic{JoinRateLimitPerPubkeyHourly: -1}, now)
		for i := 0; i < 30; i++ {
			assert.NoError(t, g.Check(ctx, "g"+string(rune('a'+i)), pkAlice))
		}
	})

	t.Run("redis error fails open", func(t *testing.T) {
		g := newTestGuard(&fakeDistinctCounter{err: errors.New("redis down")}, config.Basic{JoinRateLimitPerPubkeyHourly: 1}, now)
		assert.NoError(t, g.Check(ctx, "g1", pkAlice))
		assert.NoError(t, g.Check(ctx, "g2", pkAlice))
	})

	t.Run("no redis configured", func(t *testing.T) {
		assert.NoError(t, newJoinRateGuard(config.Env{}, nil).Check(ctx, "g1", pkAlice))
		var nilGuard *JoinRateGuard
		assert.NoError(t, nilGuard.Check(ctx, "g1", pkAlice))
	})
}
