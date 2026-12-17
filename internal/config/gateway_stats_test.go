package config

import (
	"strings"
	"testing"

	"github.com/spf13/viper"
)

// [GatewayStats] RetentionDays: unset = 150, 0 = off, a number is taken as is; JSON (ENV_CONTENTS) and TOML.
func TestGatewayStatsRetentionDays(t *testing.T) {
	t.Cleanup(func() { EnvConfig = Env{} })
	cases := []struct {
		name, json, toml string
		want             int
	}{
		{"unset", `{"Basic":{"Env":"release"}}`, "[Basic]\nEnv = \"release\"\n", DefaultGatewayStatsRetentionDays},
		{"off", `{"GatewayStats":{"RetentionDays":0}}`, "[GatewayStats]\nRetentionDays = 0\n", 0},
		{"set", `{"GatewayStats":{"RetentionDays":30}}`, "[GatewayStats]\nRetentionDays = 30\n", 30},
	}
	for _, c := range cases {
		t.Run(c.name+"/json", func(t *testing.T) {
			EnvConfig = Env{}
			t.Setenv("ENV_CONTENTS", c.json)
			got, err := NewEnv().GatewayStats.GetRetentionDays()
			if err != nil || got != c.want {
				t.Fatalf("got (%d, %v), want %d", got, err, c.want)
			}
		})
		t.Run(c.name+"/toml", func(t *testing.T) {
			v := viper.New()
			v.SetConfigType("toml")
			if err := v.ReadConfig(strings.NewReader(c.toml)); err != nil {
				t.Fatal(err)
			}
			var e Env
			if err := v.Unmarshal(&e); err != nil {
				t.Fatal(err)
			}
			got, err := e.GatewayStats.GetRetentionDays()
			if err != nil || got != c.want {
				t.Fatalf("got (%d, %v), want %d", got, err, c.want)
			}
		})
	}
}

func TestGatewayStatsRetentionDaysNegative(t *testing.T) {
	v := -1
	if _, err := (GatewayStats{RetentionDays: &v}).GetRetentionDays(); err == nil {
		t.Fatal("a negative value must be refused")
	}
}
