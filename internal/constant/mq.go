package constant

import "time"

// common
const (
	TopicPlaceOrder  = "place_order"
	TopicCancelOrder = "cancel_order"
)

// normal
const (
	TopicTrade              = "trade"
	TopicFillOrder          = "fill_order"
	TopicCancelOrderSuccess = "cancel_order_success"
	TopicPlate              = "plate"
)

// simulation
const (
	TopicQuote                 = "quote"
	TopicExternalMarket        = "external_market"
	TopicSimulationExecution   = "execute_simulation"
	TopicSimulationOrder       = "simulation_order_update"
	TopicSimulationRejected    = "simulation_execution_rejected"
	TopicSimulationEventFill   = "fill_simulation"
	TopicSimulationEventCancel = "cancel_simulation"
)

const (
	GroupMarket         = "market"
	GroupMatching       = "matching"
	GroupSettlement     = "exchange"
	GroupSettlementMark = "settlement-mark"
	GroupInternalMark   = "internal-spot-mark"
)

const (
	KafkaBatchTimeout           = 10 * time.Millisecond
	KafkaLookupTimeout          = 5 * time.Second
	KafkaLookupLogEvery         = 10
	KafkaPartitionWatchInterval = 3 * time.Second
	KafkaMaxBytes               = 10 << 20
	KafkaRetryDelay             = time.Second
	PublishTimeout              = 5 * time.Second
	FeedPublishTimeout          = 2 * time.Second
	OutboxPollInterval          = 100 * time.Millisecond
)
