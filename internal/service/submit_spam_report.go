package service

import (
	"encoding/hex"
	"fmt"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/logmask"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/repo"
)

// SubmitSpamReportService provides methods to get user group IDs
type SubmitSpamReportService struct {
	repo *repo.SubmitSpamReportRepo
	// now is the source of the report time: the moment the server receives the request. Replaceable in tests.
	now func() time.Time
}

// NewSubmitSpamReportService creates a new instance of SubmitSpamReportService
func NewSubmitSpamReportService(repo *repo.SubmitSpamReportRepo) *SubmitSpamReportService {
	return &SubmitSpamReportService{
		repo: repo,
		now:  time.Now,
	}
}

// Save to repo
func (s *SubmitSpamReportService) Save(
	ctx *apicontext.ApiContext,
	params req.PostSubmitSpamReportParams,
	pubkey string,
) error {
	ctx.Trace()

	// 1. Convert pubkey
	hexPubKey, err := hex.DecodeString(pubkey)
	if err != nil {
		log.WithTraceIds(ctx.GetTraceId(), ctx.GetRootTraceId()).Debugf("[SubmitSpamReportService][Save] pubkey header is not hex, stored empty, pubkey=%s: %v", logmask.Pubkey(pubkey), err)
		hexPubKey = make([]byte, 0)
	}

	// 2. The report time always uses the moment the server receives the request. It used to take the Timestamp request header (the client clock, which can be rewritten or skewed),
	//   and neither the order of reports nor the handling deadline may depend on it; the Timestamp request header is used only for gateway signature verification and is no longer read here.
	createdAt := s.now().Unix()

	if _, err := s.repo.Save(ctx, params, hexPubKey, createdAt); err != nil {
		return xerror.WithCause(xerror.SubmitSpamReportSaveFailure, fmt.Errorf("[SubmitSpamReportService][Save] insert: %w", err))
	}

	return nil
}
