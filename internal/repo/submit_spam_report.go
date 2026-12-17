package repo

import (
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/ent"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/infra"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
)

// SubmitSpamReportRepo provides methods to interact with the GroupMembership data
type SubmitSpamReportRepo struct {
	db *infra.MossDBClient
}

// NewSubmitSpamReportRepo creates a new instance of SubmitSpamReportRepo
func NewSubmitSpamReportRepo(db *infra.MossDBClient) *SubmitSpamReportRepo {
	return &SubmitSpamReportRepo{db: db}
}

// Save retrieves all group IDs associated with a given member public key.
func (repo *SubmitSpamReportRepo) Save(
	ctx *apicontext.ApiContext,
	params req.PostSubmitSpamReportParams,
	hexPubKey []byte,
	timestamp int64,
) (r *ent.SubmitSpamReport, e error) {
	ctx.Trace()

	result, err := repo.db.Client.SubmitSpamReport.
		Create().
		SetReportHexPubKey(hexPubKey).
		SetType(params.Type).
		SetReportID(params.ReportID).
		SetCreatedAt(timestamp).
		Save(ctx)
	if err != nil {
		return result, err
	}

	return result, nil
}
