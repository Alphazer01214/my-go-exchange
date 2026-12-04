package constant

import "fmt"

var (
	ErrAccountNotFound              = fmt.Errorf("account not found")
	ErrAccountInsufficientBalance   = fmt.Errorf("insufficient balance")
	ErrAccountInvalidFrozenAmount   = fmt.Errorf("invalid frozen amount")
	ErrAccountIncreaseBalanceFailed = fmt.Errorf("increase balance failed")
)

var (
	ErrAssetNotFound        = fmt.Errorf("asset not found")
	ErrAssetNotWithdrawable = fmt.Errorf("asset not withdrawable")
)

var (
	ErrInvalidNumber  = fmt.Errorf("invalid number")
	ErrInvalidAddress = fmt.Errorf("invalid address")
)

// settlement
var (
	ErrSettlementInconsistent = fmt.Errorf("settlement inconsistent")
)
