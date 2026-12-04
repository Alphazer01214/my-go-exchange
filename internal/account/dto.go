package account

type WithdrawReq struct {
	Asset string `json:"asset"`
	Amount string `json:"amount"`
	Address string `json:"address"`
	// Tag string `json:"tag,omitempty"`
}