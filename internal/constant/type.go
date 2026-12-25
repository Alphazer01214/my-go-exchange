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
	OrderTypeLimit  = "limit"
	OrderTypeMarket = "market"
)

const (
	InstrumentTypeSpot      = "spot"
	InstrumentTypePerpetual = "perpetual"
)
