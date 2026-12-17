package service

import (
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
)

type GetGroupBotInfoService struct {
	botPubkey string
}

// NewGetGroupBotInfoService parses the bot public key at construction; when the configured value has a bad format it returns an error and the service fails to start.
func NewGetGroupBotInfoService(env config.Env) (*GetGroupBotInfoService, error) {
	botPubkey, err := env.Basic.GetGroupBotPubkey()
	if err != nil {
		return nil, err
	}
	return &GetGroupBotInfoService{botPubkey: botPubkey}, nil
}

// GetGroupBotInfo retrieves the Bot's public key information
func (s *GetGroupBotInfoService) GetGroupBotInfo(
	ctx *apicontext.ApiContext,
) (res.GetGroupBotInfoResponse, int, error) {
	ctx.Trace()

	var resData res.GetGroupBotInfoResponse
	resData.NostrPubkey = ""

	if s.botPubkey == "" {
		return resData, 404, xerror.BotPublicKeyNotFound
	}

	resData.NostrPubkey = s.botPubkey

	return resData, 0, nil
}
