package service

import (
	"testing"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/constant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testOtherBotPubkey = "98cca4edd8127d1d1273a81fa6e4deb99ee736f233410ca15330528fadeeba61"

func envWithBotPubkey(pubkey string) config.Env {
	return config.Env{Basic: config.Basic{GroupBotPubkey: pubkey}}
}

// When not configured, the placeholder constant.DefaultGroupBotPubkey is returned
func TestGetGroupBotInfo_DefaultKeepsOldBehavior(t *testing.T) {
	svc, err := NewGetGroupBotInfoService(envWithBotPubkey(""))
	require.NoError(t, err)

	resData, code, err := svc.GetGroupBotInfo(apicontext.New())
	assert.NoError(t, err)
	assert.Equal(t, 0, code)
	assert.Equal(t, "9eaba1f0aff5ec12064ee5b6e7a6b4439486385081b69dc026ed87164ea1b334", resData.NostrPubkey)
	assert.Equal(t, constant.DefaultGroupBotPubkey, resData.NostrPubkey)
}

// When configured, the configured public key is returned
func TestGetGroupBotInfo_FromConfig(t *testing.T) {
	svc, err := NewGetGroupBotInfoService(envWithBotPubkey(testOtherBotPubkey))
	require.NoError(t, err)

	resData, code, err := svc.GetGroupBotInfo(apicontext.New())
	assert.NoError(t, err)
	assert.Equal(t, 0, code)
	assert.Equal(t, testOtherBotPubkey, resData.NostrPubkey)
}

// A configured value with a bad format makes construction fail and does not fall back to the default public key
func TestNewGetGroupBotInfoService_InvalidConfig(t *testing.T) {
	svc, err := NewGetGroupBotInfoService(envWithBotPubkey("not-a-pubkey"))
	assert.Error(t, err)
	assert.Nil(t, svc)
}

// Zero-value construction (bypassing the constructor) returns 4701 and does not deliver an empty public key
func TestGetGroupBotInfo_ZeroValue(t *testing.T) {
	resData, code, err := (&GetGroupBotInfoService{}).GetGroupBotInfo(apicontext.New())
	assert.Equal(t, xerror.BotPublicKeyNotFound, err)
	assert.Equal(t, 404, code)
	assert.Empty(t, resData.NostrPubkey)
}
