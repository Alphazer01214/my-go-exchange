package constant

const (
	OrderStatusNew       = "new"
	OrderStatusPartial   = "partial"
	OrderStatusFilled    = "filled"
	OrderStatusCancelled = "cancelled"
	OrderStatusRejected  = "rejected"
)

const (
	WithdrawStatusPending   = "pending"
	WithdrawStatusCompleted = "completed"
	WithdrawStatusFailed    = "failed"
)

const (
	TxStatusCompleted = "completed"
	TxStatusSuccess   = "success"
)

const (
	CancelReasonUser            = "user"
	CancelReasonSelfTrade       = "self_trade"
	CancelReasonLiquidationIOC  = "liquidation_ioc"
	CancelReasonRiskOrSelfTrade = "risk_or_self_trade"
	CancelReasonDelisted        = "delisted"
)
