package exchange_api

type PlaceSpotOrderReq struct {
	Symbol    string `json:"symbol"`
	OrderType string `json:"order_type"` // 目前只支持 limit
	OrderSide string `json:"order_side"` // buy or sell
	Price     string `json:"price"`
	Amount    string `json:"amount"` // 买：计价资产；卖：标的资产
	IsSim     bool   `json:"is_sim"` // 是否模拟交易

	ClientID int64 `json:"client_id"`
}

type PlacePerpetualOrderReq struct {
	Symbol             string `json:"symbol"`
	OrderType          string `json:"order_type"`           // 目前只支持 limit
	OrderSide          string `json:"order_side"`           // buy or sell
	PositionSide       string `json:"position_side"`        // long or short
	PositionMarginMode string `json:"position_margin_mode"` // isolated or cross

	Price      string `json:"price"`
	Amount     string `json:"amount"`
	AmountUnit string `json:"amount_unit"` // base/quote/contract，默认 base
	Leverage   string `json:"leverage"`
	IsSim      bool   `json:"is_sim"`

	ClientID int64 `json:"client_id"`
}

type CancelOrderReq struct {
	IsSim    *bool  `json:"is_sim"` // 缺省时根据本人原单确定环境
	OrderID  string `json:"order_id"`
	ClientID int64  `json:"client_id"`
}

type CancelAllReq struct {
	Symbol string `json:"symbol" binding:"required"`
	IsSim  bool   `json:"is_sim"`
}
