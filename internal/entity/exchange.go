package entity

import "github.com/shopspring/decimal"

// TradingPair 交易对 弃用
type TradingPair struct {
	Symbol     string          `gorm:"varchar(32)" json:"symbol"`     // BTC/USDT
	BaseAsset  string          `gorm:"varchar(32)" json:"base_asset"` // BTC
	BaseStep   decimal.Decimal `gorm:"numeric(38,18)" json:"base_step"`
	QuoteAsset string          `gorm:"varchar(32)" json:"quote_asset"` // USDT
	QuoteStep  decimal.Decimal `gorm:"numeric(38,18)" json:"quote_step"`

	PriceTick  decimal.Decimal `gorm:"numeric(38,18)" json:"price_tick"`
	AmountStep decimal.Decimal `gorm:"numeric(38,18)" json:"amount_step"`

	MinSellPrice decimal.Decimal `gorm:"numeric(38,18)" json:"min_sell_price"`
	MaxBuyPrice  decimal.Decimal `gorm:"numeric(38,18)" json:"max_buy_price"`

	// MinTurnover 最小成交额
	MinTurnover decimal.Decimal `gorm:"numeric(38,18)" json:"min_turnover"`
	// 下单量
	MinVolume        decimal.Decimal `gorm:"numeric(38,18)" json:"min_volume"` // 最小下单量
	MaxVolume        decimal.Decimal `gorm:"numeric(38,18)" json:"max_volume"`
	Enable           bool            `json:"enable"`
	EnableExchange   bool            `json:"enable_exchange"`
	EnableMarketBuy  bool            `json:"enable_market_buy"`
	EnableMarketSell bool            `json:"enable_market_sell"`
	Fee              decimal.Decimal `gorm:"numeric(8,4)" json:"fee"`

	CreatedAt int64 `json:"created_at"`
	UpdatedAt int64 `json:"updated_at"`
}
type Asset struct {
	//ID     int64  `gorm:"primaryKey" json:"id"`
	Name   string `gorm:"varchar(128)" json:"name"`             // Bitcoin
	Symbol string `gorm:"varchar(32);primaryKey" json:"symbol"` // BTC
	Type   string `json:"asset_type"`                           // Crypto, Fiat

	Scale           int             `json:"scale"`
	Step            decimal.Decimal `gorm:"numeric(38,18)" json:"step"` // 交易步长（最小交易单位），如 0.001
	WithdrawFeeRate decimal.Decimal `gorm:"numeric(38,18)" json:"withdraw_fee_rate"`
	Enabled         bool            `json:"enabled"`
	EnableWithdraw  bool            `json:"enable_withdraw"`

	CreatedAt int64 `json:"created_at"`
	UpdatedAt int64 `json:"updated_at"`
}

type Instrument struct {
	MarkPrice     decimal.Decimal `gorm:"type:numeric(38,18)" json:"mark_price"`
	MarkAt        int64           `json:"mark_at"`
	LastFundingAt int64           `json:"last_funding_at"`
	Symbol        string          `gorm:"varchar(128);primaryKey" json:"symbol"` // BTC/USDT  BTCUSDT
	Type          string          `gorm:"varchar(32)" json:"type"`               // spot/perpetual
	BaseAsset     string          `gorm:"varchar(32)" json:"base_asset"`         // BTC
	QuoteAsset    string          `gorm:"varchar(32)" json:"quote_asset"`        // USDT
	SettleAsset   string          `gorm:"varchar(32)" json:"settle_asset"`

	BaseStep  decimal.Decimal `gorm:"numeric(38,18)" json:"base_step"`
	QuoteStep decimal.Decimal `gorm:"numeric(38,18)" json:"quote_step"`

	PriceTick  decimal.Decimal `gorm:"numeric(38,18)" json:"price_tick"`
	AmountStep decimal.Decimal `gorm:"numeric(38,18)" json:"amount_step"`

	MinVolume decimal.Decimal `gorm:"numeric(38,18)" json:"min_volume"`
	MaxVolume decimal.Decimal `gorm:"numeric(38,18)" json:"max_volume"`

	FundingFeeRate decimal.Decimal `gorm:"numeric(38,18)" json:"funding_fee_rate"`
	MakerFeeRate   decimal.Decimal `gorm:"numeric(38,18)" json:"maker_fee_rate"`
	TakerFeeRate   decimal.Decimal `gorm:"numeric(38,18)" json:"taker_fee_rate"`
	BuyFeeRate     decimal.Decimal `gorm:"numeric(38,18)" json:"buy_fee_rate"`
	SellFeeRate    decimal.Decimal `gorm:"numeric(38,18)" json:"sell_fee_rate"`

	MaxLeverage           decimal.Decimal `gorm:"numeric(38,18)" json:"max_leverage"`
	ContractMultiplier    decimal.Decimal `gorm:"numeric(38,18)" json:"contract_multiplier"`
	MaintenanceMarginRate decimal.Decimal `gorm:"numeric(10,2)" json:"maintenance_margin_rate"`
	FundingInterval       int             `json:"funding_interval"`

	Enable           bool `json:"enable"`
	EnableExchange   bool `json:"enable_exchange"`
	EnableMarketBuy  bool `json:"enable_market_buy"`
	EnableMarketSell bool `json:"enable_market_sell"`

	CreatedAt int64 `json:"created_at"`
	UpdatedAt int64 `json:"updated_at"`
}

// Order 委托单，现货合约共用
type Order struct {
	// Nil FeeRate identifies pre-migration orders with unknown reserves.
	FeeRate            *decimal.Decimal `gorm:"type:numeric(38,18)" json:"-"`
	CancelRemainAmount *decimal.Decimal `gorm:"type:numeric(38,18)" json:"-"`
	SimulationFeeRate  decimal.Decimal  `gorm:"type:numeric(38,18);default:0" json:"-"`
	ID                 int64            `gorm:"primaryKey" json:"id"`
	OrderID            string           `gorm:"varchar(64);uniqueIndex" json:"order_id"` // uuid
	MemberID           int64            `gorm:"not null" json:"member_id"`
	AccountID          int64            `gorm:"not null" json:"account_id"`
	ClientID           int64            `gorm:"not null" json:"client_id"`

	Symbol             string `json:"symbol"`
	InstrumentType     string `json:"instrument_type"`      // spot/perpetual
	OrderType          string `json:"order_type"`           // limit/market
	OrderSide          string `json:"order_side"`           // buy/sell
	PositionSide       string `json:"position_side"`        // long/short
	PositionMarginMode string `json:"position_margin_mode"` // isolated/cross

	Margin      decimal.Decimal `gorm:"numeric(38,18)" json:"margin"`
	Price       decimal.Decimal `gorm:"numeric(38,18)" json:"price"`
	BaseAmount  decimal.Decimal `gorm:"numeric(38,18)" json:"base_amount"`  // base asset 数量
	QuoteAmount decimal.Decimal `gorm:"numeric(38,18)" json:"quote_amount"` // quote asset
	//TradedAmount decimal.Decimal `gorm:"numeric(38,18)" json:"traded_amount"` // 已交易 base asset 量
	RemainAmount decimal.Decimal `gorm:"numeric(38,18)" json:"remain_amount"` // 剩余 base asset 量
	Turnover     decimal.Decimal `gorm:"numeric(38,18)" json:"turnover"`      // quote asset 成交金额
	Fee          decimal.Decimal `gorm:"numeric(38,18)" json:"fee"`

	Leverage decimal.Decimal `gorm:"numeric(38,18)" json:"leverage"`

	Status       string `json:"status"`
	IsSimulation bool   `gorm:"default:false" json:"is_simulation"`

	CreatedAt   int64 `json:"created_at"`
	UpdatedAt   int64 `json:"updated_at"`
	CompletedAt int64 `json:"completed_at"`
	CancelledAt int64 `json:"cancelled_at"`
	ExpiredAt   int64 `json:"expired_at"`
}

func (Position) TableName() string { return "exchange.position" }

type Position struct {
	Liquidating  bool   `json:"liquidating"`
	ID           int64  `gorm:"primaryKey" json:"id"`
	PositionID   string `gorm:"varchar(64);uniqueIndex" json:"position_id"` // uuid
	AccountID    int64  `gorm:"not null;uniqueIndex:ui_position_account_symbol_side" json:"account_id"`
	Symbol       string `gorm:"uniqueIndex:ui_position_account_symbol_side" json:"symbol"`
	PositionSide string `gorm:"uniqueIndex:ui_position_account_symbol_side" json:"position_side"` // long/short
	MarginMode   string `json:"margin_mode"`                                                      // isolated/cross

	Amount           decimal.Decimal `gorm:"numeric(38,18)" json:"amount"`
	EntryPrice       decimal.Decimal `gorm:"numeric(38,18)" json:"entry_price"` // 开仓均价
	MarkPrice        decimal.Decimal `gorm:"numeric(38,18)" json:"mark_price"`
	LiquidationPrice decimal.Decimal `gorm:"numeric(38,18)" json:"liquidation_price"` // 强平价
	Leverage         decimal.Decimal `gorm:"numeric(38,18)" json:"leverage"`
	Margin           decimal.Decimal `gorm:"numeric(38,18)" json:"margin"`
	UnrealizedPnl    decimal.Decimal `gorm:"numeric(38,18)" json:"unrealized_pnl"`
	RealizedPnl      decimal.Decimal `gorm:"numeric(38,18)" json:"realized_pnl"`

	IsSimulation bool `gorm:"-" json:"is_simulation"`

	CreatedAt int64 `json:"created_at"`
	UpdatedAt int64 `json:"updated_at"`
}

// CancelOrderEvent reports the final unmatched quantity after removal from the book.
type CancelOrderEvent struct {
	OrderID      string          `json:"order_id"`
	MemberID     int64           `json:"member_id"`
	Symbol       string          `json:"symbol"`
	RemainAmount decimal.Decimal `json:"remain_amount"`
	CancelledAt  int64           `json:"cancelled_at"`
	Reason       string          `json:"reason"`
}

// TradeEvent is one execution in a trade topic batch.
type TradeEvent struct {
	ID           int64  `gorm:"primaryKey" json:"id"`
	Seq          int64  `json:"seq"`
	Symbol       string `json:"symbol"`
	TradeID      string `gorm:"varchar(64)" json:"trade_id"`
	MakerOrderID string `gorm:"varchar(64)" json:"maker_order_id"`
	TakerOrderID string `gorm:"varchar(64)" json:"taker_order_id"`
	BuyOrderID   string `gorm:"varchar(64)" json:"buy_order_id"`
	SellOrderID  string `gorm:"varchar(64)" json:"sell_order_id"`
	// TakerOrderSide string `json:"taker_order_side"` // buy/sell

	Price    decimal.Decimal `gorm:"numeric(38,18)" json:"price"`
	Amount   decimal.Decimal `gorm:"numeric(38,18)" json:"amount"`
	Turnover decimal.Decimal `gorm:"numeric(38,18)" json:"turnover"`

	CreatedAt int64 `json:"created_at"`
}

// TradeDetail 交易明细，幂等设计，创建 order_id-trade_id 的唯一索引
type TradeDetail struct {
	TradeID   string          `gorm:"varchar(64);primaryKey" json:"trade_id"`
	OrderID   string          `gorm:"varchar(64);primaryKey" json:"order_id"`
	Symbol    string          `gorm:"varchar(64)" json:"symbol"`
	OrderSide string          `json:"order_side"` // buy/sell
	Price     decimal.Decimal `gorm:"numeric(38,18)" json:"price"`
	Amount    decimal.Decimal `gorm:"numeric(38,18)" json:"amount"`
	Turnover  decimal.Decimal `gorm:"numeric(38,18)" json:"turnover"`
	Fee       decimal.Decimal `gorm:"numeric(38,18)" json:"fee"`
	Timestamp int64           `json:"timestamp"`
}

func (Asset) TableName() string       { return "exchange.asset" }
func (Instrument) TableName() string  { return "exchange.instrument" }
func (Order) TableName() string       { return "exchange.order" }
func (TradeDetail) TableName() string { return "exchange.trade_detail" }

// SimulationEvent 模拟交易事件
type SimulationEvent struct {
	EventType string          `json:"event_type"`
	OrderSeq  int64           `json:"order_seq"`
	QuoteSeq  int64           `json:"quote_seq"`
	TradeID   string          `gorm:"varchar(64);primaryKey" json:"trade_id"`
	OrderID   string          `gorm:"varchar(64);primaryKey" json:"order_id"`
	Symbol    string          `gorm:"varchar(64)" json:"symbol"`
	Price     decimal.Decimal `gorm:"numeric(38,18)" json:"price"`
	Amount    decimal.Decimal `gorm:"numeric(38,18)" json:"amount"`
	Turnover  decimal.Decimal `gorm:"numeric(38,18)" json:"turnover"`
	Fee       decimal.Decimal `gorm:"numeric(38,18)" json:"fee"`
	Timestamp int64           `json:"timestamp"`
}

type OrderCommand struct {
	ID      int64
	OrderID string
	Topic   string
}

func (OrderCommand) TableName() string { return "exchange.order_outbox" }
