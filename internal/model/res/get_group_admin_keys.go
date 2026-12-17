package res

type GetAdminKeysAllResponse struct {
	AdminKeysList []GetAdminKeysResponse `json:"adminKeysList"`
}

type GetAdminKeysResponse struct {
	GroupID   string         `json:"groupId"`
	AdminKeys []AdminKeyInfo `json:"adminPrivateKeys"`
}

type AdminKeyInfo struct {
	EncryptPubkey string `json:"encryptPubkey"`
	EncryptedKey  string `json:"encryptedPrivateKey"`
	CreatedAt     int64  `json:"createdAt"`
}
