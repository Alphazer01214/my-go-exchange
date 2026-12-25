package exchange_api

const (
	AmountUnitBase     = "base"
	AmountUnitQuote    = "quote"
	AmountUnitContract = "contract"

	MarginModeIsolated = "isolated"
	MarginModeCross    = "cross"
)

type PlaceSpotOrderReq struct {
	Symbol    string `json:"symbol"`
	OrderSide string `json:"order_side"` // buy or sell
	OrderType string `json:"order_type"` // 目前只支持 limit
	Price     string `json:"price"`
	Amount    string `json:"amount"` // 买：计价资产；卖：标的资产
	IsSim	 bool   `json:"is_sim"` // 是否模拟交易

	ClientID int64 `json:"client_id"`
}

type PlacePerpetualOrderReq struct {
	Symbol             string `json:"symbol"`
	OrderType          string `json:"order_type"`           // 目前只支持 limit
	OrderSide          string `json:"order_side"`           // buy or sell
	PositionSide       string `json:"position_side"`        // long or short
	PositionMarginMode string `json:"position_margin_mode"` // isolated or cross
	IsSim             bool   `json:"is_sim"`               // 是否模拟交易

	Price      string `json:"price"`
	Amount     string `json:"amount"`
	AmountUnit string `json:"amount_unit"` // base/quote/contract，默认 base
	Leverage   string `json:"leverage"`

	ClientID int64 `json:"client_id"`
}

type CancelOrderReq struct {
	OrderID  string `json:"order_id"`
	ClientID int64  `json:"client_id"`
}
