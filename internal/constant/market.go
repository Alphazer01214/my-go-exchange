package constant

import "time"

const (
	KlinePeriod1m  = "1m"
	KlinePeriod5m  = "5m"
	KlinePeriod15m = "15m"
	KlinePeriod30m = "30m"
	KlinePeriod1h  = "1h"
	KlinePeriod4h  = "4h"
	KlinePeriod1d  = "1d"
)

const (
	MarketSourceExchange  = "exchange"
	MarketSourceBinance   = "binance"
	PlateSideBid          = "bid"
	PlateSideAsk          = "ask"
	MarketSymbolPattern   = "^[A-Za-z0-9_-]+(/[A-Za-z0-9_-]+)?$"
	MaxSymbolLength       = 64
	DefaultHistoryLimit   = "100"
	MaxHistoryLimit       = 500
	MinuteMillis          = int64(time.Minute / time.Millisecond)
	TickerWindowMillis    = 24 * 60 * MinuteMillis
	TickerRefreshSeconds  = 5
	MarketRefreshInterval = time.Second
)

const (
	MarketEventChannel    = "market:event"
	PlateKeyPrefix        = "market:plate"
	TickerKey             = "ticker"
	TradeCollectionPrefix = "trade_"
	KlineCollectionPrefix = "kline_"
	KlineCollectionSuffix = "_" + KlinePeriod1m
)
