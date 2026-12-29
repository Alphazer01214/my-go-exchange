package constant

import "time"

const (
	BinancePairPattern  = "^[A-Z0-9]+(/[A-Z0-9]+)?$"
	BinanceDepthStream  = "depth20@100ms"
	BinanceTradeStream  = "trade"
	BinanceTickerStream = "ticker"
	BinanceKlineStream  = "kline_" + KlinePeriod1m

	BinanceRetryDelay       = time.Second
	BinanceMaxRetryDelay    = 30 * time.Second
	BinanceRetryResetAfter  = time.Minute
	BinanceHandshakeTimeout = 10 * time.Second
	BinanceReadTimeout      = 10 * time.Second
	BinanceReadLimit        = 1 << 20
	BinanceQueueSize        = 4096
	BinanceFlushInterval    = 50 * time.Millisecond
	BinanceMaxBacklog       = 2 * time.Second
	BinanceTradeBatchSize   = 256
)
