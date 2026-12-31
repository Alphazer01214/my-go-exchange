package constant

const (
	AccountTypeFunding     = "funding"
	FundStatusPending      = "pending"
	FundStatusCompleted    = "completed"
	FundStatusRejected     = "rejected"
	AdminActionFundApprove = "fund.approve"
	AdminActionFundReject  = "fund.reject"
	FundReferenceFormat    = "fund:%d"
	FundClientIDPattern    = "^[a-zA-Z0-9_-]{1,64}$"
	MaxFundAssetBytes      = 64
	MaxFundAddressRunes    = 256
	MaxFundReasonRunes     = 256
)

const (
	AccountTypeSpot          = InstrumentTypeSpot
	AccountOpened            = "opened"
	AccountDisabled          = "disabled"
	AccountAgreementVersion  = "account-v1"
	ContractAgreementVersion = "contract-v1"
	ContractAsset            = "USDT"
)

const (
	TxTypeTransferIn        = "transfer_in"
	TxTypeTransferOut       = "transfer_out"
	TransferReferenceFormat = "transfer:%d"
)
