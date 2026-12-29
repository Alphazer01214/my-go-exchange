package exchange_api

import "errors"

var (
	ErrInvalidRequest  = errors.New("invalid request")
	ErrClientConflict  = errors.New("client_id already used for a different order")
	ErrLegacyReserve   = errors.New("legacy reserve requires reconciliation")
	ErrMarkUnavailable = errors.New("perpetual mark price unavailable or stale")
)
