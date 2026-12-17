package req

// Block structure for Slack API
type Block struct {
	Type string `json:"type"`
	Text Text   `json:"text"`
}

// Text structure used within a block
type Text struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type PostToSlackRequest struct {
	// Text string `json:"s"`
	Blocks []Block `json:"blocks"`
}
