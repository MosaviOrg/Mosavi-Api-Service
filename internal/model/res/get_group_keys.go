package res

type GetSessionKeysAllResponse struct {
	SessionKeysList []GetSessionKeysResponse `json:"sessionKeysList"`
}

type GetSessionKeysResponse struct {
	GroupID     string           `json:"groupId"`
	SessionKeys []SessionKeyInfo `json:"sessionKeys"`
}

type SessionKeyInfo struct {
	EncryptPubkey string `json:"encryptPubkey"`
	SessionKey    string `json:"encryptedSessionKey"`
	CreatedAt     int64  `json:"createdAt"`
	DecryptType   int    `json:"decryptType"`
}

type GetGenPubkeyByGroupId struct {
	GenPubkey string `json:"genPubkey"`
}
