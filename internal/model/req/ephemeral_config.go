package req

type EphemeralConfig struct {
	Type    string `json:"type"`
	ChatId  string `json:"chatId"`
	TTLSecs int64  `json:"ttlSecs"`
	// PeerPubkey public key (hex) of the other party in a direct chat. Required when type=dm, used to verify that chatId belongs to the requester
	PeerPubkey string `json:"peerPubkey"`
}
