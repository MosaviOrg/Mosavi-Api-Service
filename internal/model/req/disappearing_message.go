package req

// GetDisappearingMessageStatusRequest represents the request for getting message status
type GetDisappearingMessageStatusRequest struct {
	Events []string `json:"events" binding:"required,dive,required"`
}

// DisappearingMessageOpenEvent represents a single event in the open request
type DisappearingMessageOpenEvent struct {
	ID     string `json:"id" binding:"required"`          // message ID
	BurnAt int64  `json:"burnAt" binding:"required,gt=0"` // message destruction time
}

// UpdateDisappearingMessageStatusRequest represents the request for updating message status
type UpdateDisappearingMessageStatusRequest struct {
	Events []DisappearingMessageOpenEvent `json:"events" binding:"required,dive"`
}
