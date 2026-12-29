package constant

import "time"

const (
	APIPrefix               = "/api/v1"
	MaxPort                 = 65535
	DefaultPage             = "1"
	DefaultPageSize         = "20"
	MaxPage                 = 1000000
	MaxPageSize             = 100
	PostgresUniqueViolation = "23505"
	DefaultHost             = "localhost"
	ModeDev                 = "dev"
	ShutdownTimeout         = 5 * time.Second
	MongoConnectTimeout     = 10 * time.Second
	MongoDatabase           = "exchange"
)

const (
	ServiceMember      = "member"
	ServiceAccount     = "account"
	ServiceExchangeAPI = "exchange_api"
	ServiceMarket      = "market"
	ServiceMatching    = "matching"
	ServiceSocial      = "social"
	ServiceSettlement  = "settlement"
	ServiceSimulation  = "simulation"
	ServiceTradebot    = "tradebot"
)

const (
	PortMember      = "6001"
	PortAccount     = "6002"
	PortExchangeAPI = "6003"
	PortMarket      = "6004"
	PortMatching    = "6005"
	PortSocial      = "6006"
	PortSettlement  = "6007"
	PortSimulation  = "6008"
)
