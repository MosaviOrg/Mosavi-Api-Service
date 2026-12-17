package res

type GetWalletAgreementResponse struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data Data   `json:"data"`
}

type Data struct {
	WalletStatus  string      `json:"walletStatus"`
	AgreementList interface{} `json:"agreementList"`
}
