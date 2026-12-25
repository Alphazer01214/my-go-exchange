// Package binance adapts public spot WebSocket streams to simulation quotes
// and market snapshots. It has no authenticated trading endpoints.
package binance

import "my-go-exchange/internal/simulation"

var _ simulation.Provider = (*Client)(nil)
