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
	Symbol      string `gorm:"varchar(128);primaryKey" json:"symbol"` // BTC/USDT  BTCUSDT
	Type        string `gorm:"varchar(32)" json:"type"`               // spot/perpetual
	BaseAsset   string `gorm:"varchar(32)" json:"base_asset"`         // BTC
	QuoteAsset  string `gorm:"varchar(32)" json:"quote_asset"`        // USDT
	SettleAsset string `gorm:"varchar(32)" json:"settle_asset"`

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
	ID        int64  `gorm:"primaryKey" json:"id"`
	OrderID   string `gorm:"varchar(64);uniqueIndex" json:"order_id"` // uuid
	MemberID  int64  `gorm:"not null" json:"member_id"`
	AccountID int64  `gorm:"not null" json:"account_id"`
	ClientID  int64  `gorm:"not null" json:"client_id"`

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

	Status string `json:"status"`

	CreatedAt   int64 `json:"created_at"`
	UpdatedAt   int64 `json:"updated_at"`
	CompletedAt int64 `json:"completed_at"`
	CancelledAt int64 `json:"cancelled_at"`
	ExpiredAt   int64 `json:"expired_at"`
}

type Position struct {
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

	CreatedAt int64 `json:"created_at"`
	UpdatedAt int64 `json:"updated_at"`
}

// TradeEvent 交易事件 topic: exchange-trade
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

// MarketEvent Redis Pub/Sub 事件
type MarketEvent struct {
	Topic string      `json:"topic"`
	Data  interface{} `json:"data"`
}

type Plate struct {
	Symbol    string      `json:"symbol"`
	Items     []PlateItem `json:"items"`
	Timestamp int64       `json:"timestamp"`
}

type PlateItem struct {
	Price  decimal.Decimal `gorm:"numeric(38,18)" json:"price"`
	Amount decimal.Decimal `gorm:"numeric(38,18)" json:"amount"`
}

type KLine struct {
	Symbol string          `json:"symbol"`
	OpenAt int64           `json:"open_at"`
	Open   decimal.Decimal `gorm:"numeric(38,18)" json:"open"`
	Close  decimal.Decimal `gorm:"numeric(38,18)" json:"close"`
	High   decimal.Decimal `gorm:"numeric(38,18)" json:"high"`
	Low    decimal.Decimal `gorm:"numeric(38,18)" json:"low"`
	Volume decimal.Decimal `gorm:"numeric(38,18)" json:"volume"`

	// Period 1m, 5m, 15m, 30m, 1h, 4h, 1d, 1w, 1M
	Period string `json:"period"`
}

// Ticker 24小时行情
type Ticker struct {
	Symbol   string          `json:"symbol"`
	Open     decimal.Decimal `gorm:"numeric(38,18)" json:"open"`
	Close    decimal.Decimal `gorm:"numeric(38,18)" json:"close"`
	High     decimal.Decimal `gorm:"numeric(38,18)" json:"high"`
	Low      decimal.Decimal `gorm:"numeric(38,18)" json:"low"`
	Volume   decimal.Decimal `gorm:"numeric(38,18)" json:"volume"`
	Turnover decimal.Decimal `gorm:"numeric(38,18)" json:"turnover"`
	Change   decimal.Decimal `gorm:"numeric(38,18)" json:"change"` // 相对开盘的涨跌
}
