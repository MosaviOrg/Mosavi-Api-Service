package res

type EphemeralConfig struct {
	Type    string `json:"type"`
	ChatId  string `json:"chatId"`
	TTLSecs int64  `json:"ttlSecs"`
	Enabled bool   `json:"enabled"`
}
