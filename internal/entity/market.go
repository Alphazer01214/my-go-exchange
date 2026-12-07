package entity

import (
	"encoding/json"

	"github.com/shopspring/decimal"
)

// MarketEvent Redis Pub/Sub 事件
type MarketEvent struct {
	Topic string      `json:"topic"`
	Data  json.RawMessage `json:"data"`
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

	UpdateAt int64 `json:"update_at"`
}
