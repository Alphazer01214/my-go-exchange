package constant

import "time"

const (
	TradebotInterval       = 2 * time.Second
	TradebotOrderLifetime  = 30 * time.Second
	TradebotLevels         = 4
	TradebotRoundsPerTick  = 3
	TradebotMaxOffsetTicks = 10
	TradebotLevelTicks     = 5
	TradebotMinMidTicks    = TradebotLevels*TradebotLevelTicks + TradebotMaxOffsetTicks
	TradebotTakerDivisor   = 4

	// Reserve a client ID range so cleanup never sweeps unrelated orders.
	TradebotClientBase  int64 = 8000000000000000
	TradebotClientEnd   int64 = 8100000000000000
	TradebotIDsPerRound       = 10
	TradebotTakerOffset       = 2 * TradebotLevels
)
