// Package spot shares the accounting rules for internal spot limit orders.
package spot

import (
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"github.com/shopspring/decimal"
)

func Fee(turnover, rate decimal.Decimal) decimal.Decimal {
	return turnover.Mul(rate).Round(constant.DecimalScale)
}

// Reserve is the amount still held for this order alone. QuoteAmount keeps
// the submitted budget for idempotency, including any unusable step dust.
func Reserve(o *entity.Order) (decimal.Decimal, error) {
	if o.FeeRate == nil || o.FeeRate.IsNegative() || o.FeeRate.GreaterThan(decimal.NewFromInt(1)) ||
		o.RemainAmount.IsNegative() || o.RemainAmount.GreaterThan(o.BaseAmount) ||
		!o.Price.IsPositive() || o.Turnover.IsNegative() || !o.Fee.Equal(Fee(o.Turnover, *o.FeeRate)) {
		return decimal.Zero, constant.ErrSettlementInconsistent
	}
	switch o.OrderSide {
	case constant.OrderSideSell:
		return o.RemainAmount, nil
	case constant.OrderSideBuy:
		outstanding := o.Price.Mul(o.RemainAmount).Round(constant.DecimalScale)
		total := o.Turnover.Add(outstanding)
		if total.GreaterThan(o.QuoteAmount) {
			return decimal.Zero, constant.ErrSettlementInconsistent
		}
		return outstanding.Add(Fee(total, *o.FeeRate)).Sub(o.Fee), nil
	default:
		return decimal.Zero, constant.ErrSettlementInconsistent
	}
}
