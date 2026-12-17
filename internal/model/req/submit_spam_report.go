package req

type PostSubmitSpamReportParams struct {
	Type     string `json:"type" example:"group" binding:"required,oneof=contact group channel moment"`
	ReportID string `json:"report_id" example:"xxxxx" binding:"omitempty,hexadecimal,len=64"`
}
