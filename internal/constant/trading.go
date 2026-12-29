package constant

import "time"

const (
	// Matches NUMERIC(38,18) in the ledger.
	IntegerDigits      = 20
	DecimalScale       = 18
	OrderNumberPattern = "^[0-9]{1,%d}([.][0-9]{1,%d})?$"
	MaxClientID        = 1<<53 - 1 // Largest safe JavaScript integer.
)

const (
	QuoteMaxAge              = 3 * time.Second
	QuoteClockSkew           = time.Second
	RiskScanInterval         = time.Second
	FundingGracePeriod       = 5 * time.Second
	LiquidationRetryInterval = 5 * time.Second
	// Price bounds as percentages of the limit or mark price.
	ShortEntryMaxPercent   = 110
	LiquidationSellPercent = 95
	LiquidationBuyPercent  = 105
	PercentExponent        = -2
)

const (
	OrderBookDegree = 32
	OrderBookDepth  = 50
	MatchQueueSize  = 1000
	QuoteQueueSize  = 256
	TradeBatchSize  = 256
)
