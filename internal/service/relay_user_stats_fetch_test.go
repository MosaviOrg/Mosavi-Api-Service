package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
)

// newTestPostHogServer creates an httptest server that returns a PostHog HogQL
// response with the given iOS and Android new-user counts. Android is split into
// overseas (io.mosavi.android) and domestic buckets by $app_namespace; iOS is
// split into domestic/overseas buckets by $timezone.
func newTestPostHogServer(t *testing.T, iosCount, androidOverseas, androidDomestic, iosDomestic, iosOverseas int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Column order matches the new HogQL: platform, overseas, domestic, ios_domestic, ios_overseas, new_users
		resp := postHogQueryResponse{
			Columns: []string{"platform", "overseas", "domestic", "ios_domestic", "ios_overseas", "new_users"},
			Results: [][]json.RawMessage{
				{
					mustMarshal(t, "posthog-ios"),
					mustMarshal(t, iosCount), // non-android counts into the overseas column of the android query (the iOS branch does not consume it)
					mustMarshal(t, 0),
					mustMarshal(t, iosDomestic),
					mustMarshal(t, iosOverseas),
					mustMarshal(t, iosCount),
				},
				{
					mustMarshal(t, "posthog-android"),
					mustMarshal(t, androidOverseas),
					mustMarshal(t, androidDomestic),
					mustMarshal(t, 0),
					mustMarshal(t, 0),
					mustMarshal(t, androidOverseas+androidDomestic),
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			t.Errorf("posthog stub: encode response: %v", err)
		}
	}))
}

func mustMarshal(t *testing.T, v interface{}) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("mustMarshal: %v", err)
	}
	return json.RawMessage(b)
}

// TestFetchPostHogNewUsers tests the PostHog HogQL API call using a local httptest stub –
// no real HTTP calls or env.toml required.
func TestFetchPostHogNewUsers(t *testing.T) {
	const wantIOS, wantOverseas, wantDomestic = 5, 2, 3
	const wantAndroid = wantOverseas + wantDomestic
	const wantIOSDomestic, wantIOSOverseas = 2, 3
	day := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)

	srv := newTestPostHogServer(t, wantIOS, wantOverseas, wantDomestic, wantIOSDomestic, wantIOSOverseas)
	defer srv.Close()

	cfg := config.Env{
		PostHog: config.PostHog{
			BaseURL:   srv.URL,
			ApiKey:    "test-api-key",
			ProjectID: "test-project",
		},
	}
	svc := NewRelayUserStatsService(nil, cfg)
	ctx := apicontext.New()

	iosCount, androidCount, androidOverseas, androidDomestic, iosDomestic, iosOverseas, err := svc.fetchPostHogNewUsers(ctx, day)
	if err != nil {
		t.Fatalf("PostHog: unexpected error: %v", err)
	}
	if iosCount != wantIOS {
		t.Errorf("PostHog iOS: got %d, want %d", iosCount, wantIOS)
	}
	if androidCount != wantAndroid {
		t.Errorf("PostHog Android: got %d, want %d", androidCount, wantAndroid)
	}
	if androidOverseas != wantOverseas {
		t.Errorf("PostHog Android overseas: got %d, want %d", androidOverseas, wantOverseas)
	}
	if androidDomestic != wantDomestic {
		t.Errorf("PostHog Android domestic: got %d, want %d", androidDomestic, wantDomestic)
	}
	if iosDomestic != wantIOSDomestic {
		t.Errorf("PostHog iOS domestic: got %d, want %d", iosDomestic, wantIOSDomestic)
	}
	if iosOverseas != wantIOSOverseas {
		t.Errorf("PostHog iOS overseas: got %d, want %d", iosOverseas, wantIOSOverseas)
	}
}

// TestFetchPostHogNewUsersError verifies that an upstream failure surfaces as an
// error instead of being silently treated as zero new users (the 7/21-7/29
// stats-wipe incident was caused by a swallowed PostHog timeout).
func TestFetchPostHogNewUsersError(t *testing.T) {
	day := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	cfg := config.Env{
		PostHog: config.PostHog{
			BaseURL:   srv.URL,
			ApiKey:    "test-api-key",
			ProjectID: "test-project",
		},
	}
	svc := NewRelayUserStatsService(nil, cfg)
	ctx := apicontext.New()

	if _, _, _, _, _, _, err := svc.fetchPostHogNewUsers(ctx, day); err == nil {
		t.Fatal("PostHog fetch with 502 upstream: want error, got nil")
	}
}

// TestFetchPostHogNewUsersUnconfigured verifies that missing config is treated as
// feature-off (zeros, no error), not as a fetch failure.
func TestFetchPostHogNewUsersUnconfigured(t *testing.T) {
	day := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	svc := NewRelayUserStatsService(nil, config.Env{})
	ctx := apicontext.New()

	iosCount, androidCount, _, _, _, _, err := svc.fetchPostHogNewUsers(ctx, day)
	if err != nil {
		t.Fatalf("unconfigured PostHog: want nil error, got %v", err)
	}
	if iosCount != 0 || androidCount != 0 {
		t.Errorf("unconfigured PostHog: want zeros, got ios=%d android=%d", iosCount, androidCount)
	}
}
