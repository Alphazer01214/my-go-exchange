package account

type WithdrawReq struct {
	Asset  string `json:"asset"`
	Amount string `json:"amount"`
	IsSim  bool   `json:"is_sim"`
	// Address string `json:"address"`
	// Tag string `json:"tag,omitempty"`
}
type DepositReq struct {
	Asset  string `json:"asset"`
	Amount string `json:"amount"`
	IsSim  bool   `json:"is_sim"`
}

type CreateAccountReq struct {
	Asset string `json:"asset"`
	IsSim bool   `json:"is_sim"`
}
