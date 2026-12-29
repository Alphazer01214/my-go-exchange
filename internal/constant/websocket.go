package constant

import "time"

const (
	WSMaxTopics     = 32
	WSPongWait      = 45 * time.Second
	WSWriteWait     = 5 * time.Second
	WSPingInterval  = 20 * time.Second
	WSBufferSize    = 4096
	WSReadLimit     = 8192
	WSSendQueueSize = 256
)

const (
	WSAuth          = "auth"
	WSUnauthorized  = "unauthorized"
	WSAuthenticated = "authenticated"
	WSSub           = "sub"
	WSSubscribe     = "subscribe"
	WSSubscribed    = "subscribed"
	WSDenied        = "denied"
	WSUnsub         = "unsub"
	WSUnsubscribe   = "unsubscribe"
	WSUnsubscribed  = "unsubscribed"
	WSPing          = "ping"
	WSPong          = "pong"
	WSUnsupported   = "unsupported"
)

const (
	WSOrder       = "order"
	WSKline       = "kline"
	WSTicker      = "ticker"
	WSPlate       = "plate"
	WSTrade       = "trade"
	WSMark        = "mark"
	WSKlineSuffix = ":" + KlinePeriod1m
)
