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

// position
var (
	ErrPositionInsufficientAmount = fmt.Errorf("insufficient position amount")
	ErrPositionInvalidLeverage    = fmt.Errorf("invalid leverage")
	ErrPositionNotFound           = fmt.Errorf("position not found")
)

var (
	ErrInvalidFundRequest      = fmt.Errorf("invalid funding request")
	ErrFundConflict            = fmt.Errorf("client_id already used for a different funding request")
	ErrFundReviewed            = fmt.Errorf("funding request already reviewed")
	ErrFundingDisabled         = fmt.Errorf("funding account or asset disabled")
	ErrFundTransactionRequired = fmt.Errorf("funding decisions require an active transaction")
	ErrAdminUnavailable        = fmt.Errorf("administrator not found or disabled")
)

var (
	ErrAgreementRequired = fmt.Errorf("current agreement acceptance required")
	ErrAccountNotOpened  = fmt.Errorf("account not opened")
	ErrAccountDisabled   = fmt.Errorf("account disabled")
)

var (
	ErrInvalidTransfer         = fmt.Errorf("invalid transfer")
	ErrTransferConflict        = fmt.Errorf("client_id already used for a different transfer")
	ErrTransferMarkUnavailable = fmt.Errorf("fresh contract mark required for transfer")
	ErrTransferLimit           = fmt.Errorf("amount exceeds transferable balance")
)

var (
	ErrAdminCredentials = fmt.Errorf("invalid administrator credentials")
	ErrAdminInput       = fmt.Errorf("invalid administrator request")
	ErrAdminExists      = fmt.Errorf("administrator already initialized")
)
