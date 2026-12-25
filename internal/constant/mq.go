package constant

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
