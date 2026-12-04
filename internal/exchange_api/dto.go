package exchange_api

type PlaceOrderReq struct {
	Symbol     string  // BTCUSDT
	OrderSide  string  // buy/sell
	OrderType  string  // limit/market
	Price      string  
	Amount     string

	ClientID string
}

type PlaceSpotOrderReq struct {
	Symbol string `json:"symbol"`
	OrderSide string `json:"order_side"` // buy or sell
	OrderType string `json:"order_type"` // limit or market
	Price     string `json:"price"`      // price is required for limit orders
	Amount    string `json:"amount"`

	ClientID int64 `json:"client_id"`
}

type PlacePerpetualOrderReq struct {
	Symbol string `json:"symbol"`
	OrderType string `json:"order_type"` // limit or market
	OrderSide string `json:"order_side"` // buy or sell
	PositionSide string `json:"position_side"` // long or short
	PositionMarginMode string `json:"position_margin_mode"` // isolated or cross

	Price string `json:"price"`
	Amount string `json:"amount"`
	Margin string `json:"margin"`
	Leverage string `json:"leverage"`

	ClientID int64 `json:"client_id"`
}

type CancelOrderReq struct {
	OrderID string `json:"order_id"`
	ClientID int64 `json:"client_id"`
}