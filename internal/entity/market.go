package entity

import (
	"encoding/json"

	"github.com/shopspring/decimal"
)

// MarketEvent Redis Pub/Sub 事件
type MarketEvent struct {
	Topic string          `json:"topic"`
	Data  json.RawMessage `json:"data"`
}

type Plate struct {
	Symbol    string      `json:"symbol"`
	Side      string      `json:"side"` // bid or ask
	Items     []PlateItem `json:"items"`
	Timestamp int64       `json:"timestamp"`
}

// ExternalMarket carries public snapshots and prints, never account executions.
type ExternalMarket struct {
	Symbol string `json:"symbol"`
	Bid *Plate `json:"bid,omitempty"`
	Ask *Plate `json:"ask,omitempty"`
	Trades []TradeEvent `json:"trades,omitempty"`
	Ticker *Ticker `json:"ticker,omitempty"`
	KLine *KLine `json:"kline,omitempty"`
}

type PlateItem struct {
	Price  decimal.Decimal `gorm:"numeric(38,18)" json:"price"`
	Amount decimal.Decimal `gorm:"numeric(38,18)" json:"amount"`
}

type KLine struct {
	Symbol   string          `json:"symbol"`
	OpenAt   int64           `json:"open_at"`
	Open     decimal.Decimal `gorm:"numeric(38,18)" json:"open"`
	Close    decimal.Decimal `gorm:"numeric(38,18)" json:"close"`
	High     decimal.Decimal `gorm:"numeric(38,18)" json:"high"`
	Low      decimal.Decimal `gorm:"numeric(38,18)" json:"low"`
	Volume   decimal.Decimal `gorm:"numeric(38,18)" json:"volume"`
	Turnover decimal.Decimal `gorm:"numeric(38,18)" json:"turnover"`

	// Period 1m, 5m, 15m, 30m, 1h, 4h, 1d, 1w, 1M
	Period string `json:"period"`
}

// Ticker 24小时行情
type Ticker struct {
	Symbol   string  `json:"symbol"`
	Open     float64 `json:"open"`
	Close    float64 `json:"close"`
	High     float64 `json:"high"`
	Low      float64 `json:"low"`
	Volume   float64 `json:"volume"`
	Turnover float64 `json:"turnover"`
	Change   float64 `json:"change"` // 相对开盘的涨跌

	UpdateAt int64 `json:"update_at"`
}

// Symbol 作为交易品种统一标识（例如 BTCUSDT->BTC, NVDAUSDT/xNVDA->NVDA）
type Symbol struct {
	// ID            int64
	Name          string
	Type          string // index/stock/future/option/crypto
	RelateSymbols []string
}

type Quote struct {
	Symbol string 		`json:"symbol"`
	BidPrice decimal.Decimal `gorm:"numeric(38,18)" json:"bid_price"`
	BidAmount decimal.Decimal `gorm:"numeric(38,18)" json:"bid_amount"`
	AskPrice decimal.Decimal `gorm:"numeric(38,18)" json:"ask_price"`
	AskAmount decimal.Decimal `gorm:"numeric(38,18)" json:"ask_amount"`
	Source string `json:"source"`
	Seq int64 `json:"seq"`

	Timestamp int64 `json:"timestamp"`
}
