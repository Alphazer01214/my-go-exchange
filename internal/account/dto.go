package account

type WithdrawReq struct {
	Asset string `json:"asset"`
	Amount string `json:"amount"`
	// Address string `json:"address"`
	// Tag string `json:"tag,omitempty"`
}
type DepositReq struct {
	Asset string `json:"asset"`
	Amount string `json:"amount"`
}

type CreateAccountReq struct {
	Asset string `json:"asset"`
}