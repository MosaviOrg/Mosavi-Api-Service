package req

type PostUserAccountDeactivateParams struct {
	Event NostrEvent `json:"event"`
}

// NostrEvent Nostr event structure
type NostrEvent struct {
	ID        string     `json:"id"`         // Event ID
	Pubkey    string     `json:"pubkey"`     // Publisher public key
	CreatedAt int64      `json:"created_at"` // Unix timestamp
	Kind      int        `json:"kind"`       // 3001=post, 3002=comment, 3003=like, 5=delete
	Content   string     `json:"content"`    // Content
	Sig       string     `json:"sig"`        // Signature
	Tags      [][]string `json:"tags"`       // Tag array
}
