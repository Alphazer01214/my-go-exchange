package constant

const (
	TxTypeDeposit  = "deposit"
	TxTypeExchange = "exchange"
	TxTypeWithdraw = "withdraw"
	TxTypeTransfer = "transfer"
	TxTypeOTCBuy   = "otc_buy"
	TxTypeOTCSell  = "otc_sell"
	TxTypeReward   = "reward"
	TxTypeDevidend = "devidend" // 分红
	TxTypeMining   = "mining"   // 挖矿
)

const (
	OrderSideBuy      = "buy"
	OrderSideSell     = "sell"
	PositionSideLong  = "long"
	PositionSideShort = "short"
)

const (
	AccountTypeContract  = "contract"
	OrderTypeLiquidation = "liquidation"
	OrderTypeLimit       = "limit"
	OrderTypeMarket      = "market"
)

const (
	InstrumentTypeSpot      = "spot"
	InstrumentTypePerpetual = "perpetual"
)

const (
	MarginModeCross    = "cross"
	MarginModeIsolated = "isolated"
	AmountUnitBase     = "base"
	AmountUnitQuote    = "quote"
	AmountUnitContract = "contract"
)

const (
	TxTypeSimulationInit = "simulation_init"
	TxTypePerpetual      = "perpetual"
	TxTypeLiquidation    = "liquidation"
	TxTypeFunding        = "funding"
	SimulationAsset      = "USDT"
)

const (
	BlockchainTransactionExchange string = TxTypeExchange
	BlockchainTransactionDeposit  string = TxTypeDeposit
	BlockchainTransactionWithdraw string = TxTypeWithdraw
)
