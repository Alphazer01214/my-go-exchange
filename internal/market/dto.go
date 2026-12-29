package market

import (
	"encoding/json"

	"my-go-exchange/internal/entity"

	"github.com/shopspring/decimal"
)

type InstrumentResp struct {
	entity.Instrument
	Source      string `json:"source"`
	IsSim       bool   `json:"is_sim"`
	IndexSymbol string `json:"index_symbol,omitempty"`
}

type PlateResp struct {
	Bid json.RawMessage `json:"bid"`
	Ask json.RawMessage `json:"ask"`
}

type websocketReq struct {
	Op    string   `json:"op"`
	Args  []string `json:"args,omitempty"`
	Token string   `json:"token,omitempty"`
}

type MarkResp struct {
	Symbol          string          `json:"symbol"`
	IndexSymbol     string          `json:"index_symbol"`
	MarkPrice       decimal.Decimal `json:"mark_price"`
	MarkAt          int64           `json:"mark_at"`
	Stale           bool            `json:"stale"`
	FundingFeeRate  decimal.Decimal `json:"funding_fee_rate"`
	FundingInterval int             `json:"funding_interval"`
	LastFundingAt   int64           `json:"last_funding_at"`
	NextFundingAt   int64           `json:"next_funding_at"`
}
