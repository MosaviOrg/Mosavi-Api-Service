package config

import (
	"strings"
	"testing"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/constant"
)

const testOtherBotPubkey = "98cca4edd8127d1d1273a81fa6e4deb99ee736f233410ca15330528fadeeba61"

func TestGetGroupBotPubkey(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "falls back to the default when not configured", input: "", want: constant.DefaultGroupBotPubkey},
		{name: "falls back to the default when only whitespace", input: "  \n", want: constant.DefaultGroupBotPubkey},
		{name: "configured value is returned as is", input: testOtherBotPubkey, want: testOtherBotPubkey},
		{name: "surrounding whitespace is trimmed", input: " " + testOtherBotPubkey + "\n", want: testOtherBotPubkey},
		{name: "uppercase is normalized to lowercase", input: strings.ToUpper(testOtherBotPubkey), want: testOtherBotPubkey},
		{name: "too short", input: testOtherBotPubkey[:63], wantErr: true},
		{name: "too long", input: testOtherBotPubkey + "0", wantErr: true},
		{name: "contains non-hexadecimal characters", input: "g" + testOtherBotPubkey[1:], wantErr: true},
		{name: "npub format is not accepted", input: "npub1" + strings.Repeat("q", 58), wantErr: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Basic{GroupBotPubkey: c.input}.GetGroupBotPubkey()
			if c.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got %q", got)
				}
				if got != "" {
					t.Errorf("no public key should be returned on error, got %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != c.want {
				t.Errorf("expected %q, got %q", c.want, got)
			}
		})
	}
}

// The default value itself must pass the same validation, so the fallback value cannot be broken by mistake
func TestDefaultGroupBotPubkeyIsValid(t *testing.T) {
	got, err := Basic{GroupBotPubkey: constant.DefaultGroupBotPubkey}.GetGroupBotPubkey()
	if err != nil {
		t.Fatalf("the default public key failed validation: %v", err)
	}
	if got != constant.DefaultGroupBotPubkey {
		t.Errorf("expected %q, got %q", constant.DefaultGroupBotPubkey, got)
	}
}
