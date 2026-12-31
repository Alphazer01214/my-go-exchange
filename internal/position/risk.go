package position

import (
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"github.com/shopspring/decimal"
)

func Fresh(inst *entity.Instrument, now int64) bool {
	return inst != nil && inst.MarkPrice.IsPositive() &&
		inst.MarkAt <= now+constant.QuoteClockSkew.Milliseconds() &&
		now-inst.MarkAt <= constant.QuoteMaxAge.Milliseconds()
}

// A sell limit can execute higher than its own price. Bound the price
// of a short entry in both the reservation and matching paths.
func MaxExecution(o *entity.Order) decimal.Decimal {
	if o.OrderSide == constant.OrderSideSell && !IsReduce(o) {
		return o.Price.Mul(decimal.New(constant.ShortEntryMaxPercent, constant.PercentExponent))
	}
	return o.Price
}

// Use the same cumulative rounding for margin release and posting on partial fills.
func MarginDelta(o *entity.Order, value decimal.Decimal) decimal.Decimal {
	return o.Turnover.Add(value).DivRound(o.Leverage, constant.DecimalScale).Sub(o.Turnover.DivRound(o.Leverage, constant.DecimalScale))
}

func Reserve(o *entity.Order) (decimal.Decimal, error) {
	if o.FeeRate == nil || o.FeeRate.IsNegative() || o.FeeRate.GreaterThanOrEqual(decimal.NewFromInt(1)) ||
		!o.Leverage.IsPositive() || o.RemainAmount.IsNegative() || o.RemainAmount.GreaterThan(o.BaseAmount) ||
		(o.PositionSide != constant.PositionSideLong && o.PositionSide != constant.PositionSideShort) ||
		(o.PositionMarginMode != constant.MarginModeIsolated && o.PositionMarginMode != constant.MarginModeCross) {
		return decimal.Zero, constant.ErrSettlementInconsistent
	}
	// Reductions pay from released collateral and realized PnL. Active orders
	// reserve quantity under the same account lock at admission.
	if IsReduce(o) || o.RemainAmount.IsZero() {
		return decimal.Zero, nil
	}
	value := MaxExecution(o).Mul(o.RemainAmount)
	margin := MarginDelta(o, value)
	fee := o.Turnover.Add(value).Mul(*o.FeeRate).Round(constant.DecimalScale).Sub(o.Fee)
	if !margin.IsPositive() || fee.IsNegative() {
		return decimal.Zero, constant.ErrSettlementInconsistent
	}
	return margin.Add(fee), nil
}

func Revalue(p *entity.Position, inst *entity.Instrument) decimal.Decimal {
	p.MarkPrice = inst.MarkPrice
	p.UnrealizedPnl = inst.MarkPrice.Sub(p.EntryPrice).Mul(p.Amount).Round(constant.DecimalScale)
	p.LiquidationPrice = decimal.Zero
	if p.Amount.IsZero() {
		return decimal.Zero
	}
	rate := inst.MaintenanceMarginRate
	if p.MarginMode == constant.MarginModeIsolated {
		// Signed quantity makes the denominator 1-r for longs and 1+r for shorts.
		denominator := p.Amount.Sub(p.Amount.Abs().Mul(rate))
		if !denominator.IsZero() {
			p.LiquidationPrice = decimal.Max(decimal.Zero, p.EntryPrice.Mul(p.Amount).Sub(p.Margin).DivRound(denominator, constant.DecimalScale))
		}
	}
	return inst.MarkPrice.Mul(p.Amount.Abs()).Mul(rate).Round(constant.DecimalScale)
}

type Risk struct {
	Equity      decimal.Decimal `json:"cross_equity"`
	Maintenance decimal.Decimal `json:"cross_maintenance"`
	Free        decimal.Decimal `json:"available_to_open"`
}

// Only cross positions share collateral. Frozen order reserves count toward
// equity but are not available for another opening order.
func Assess(a *entity.Account, positions []entity.Position, insts map[string]*entity.Instrument) Risk {
	r := Risk{Equity: a.Available.Add(a.Frozen).Sub(a.Deficit)}
	pnl := decimal.Zero
	blocked := a.Deficit.IsPositive()
	for i := range positions {
		p := &positions[i]
		maintenance := Revalue(p, insts[p.Symbol])
		if p.Liquidating || (p.MarginMode == constant.MarginModeIsolated && p.Margin.Add(p.UnrealizedPnl).LessThanOrEqual(maintenance)) {
			blocked = true
		}
		if p.MarginMode == constant.MarginModeCross {
			pnl = pnl.Add(p.UnrealizedPnl)
			r.Equity = r.Equity.Add(p.Margin).Add(p.UnrealizedPnl)
			r.Maintenance = r.Maintenance.Add(maintenance)
		}
	}
	r.Free = decimal.Max(decimal.Zero, decimal.Min(a.Available.Add(decimal.Min(pnl, decimal.Zero)), r.Equity.Sub(r.Maintenance).Sub(a.Frozen)))
	if blocked {
		r.Free = decimal.Zero
	}
	return r
}

// Transferable excludes positive unrealized PnL. Frozen reserves and isolated
// margin cannot be used to cover a cross-margin shortfall after withdrawal.
func Transferable(a *entity.Account, positions []entity.Position, rules map[string]*entity.Instrument, now int64) (decimal.Decimal, error) {
	if !a.Enable || a.Deficit.IsPositive() {
		return decimal.Zero, nil
	}
	for _, p := range positions {
		if p.Liquidating {
			return decimal.Zero, nil
		}
		inst := rules[p.Symbol]
		if !Fresh(inst, now) || !inst.MaintenanceMarginRate.IsPositive() {
			return decimal.Zero, constant.ErrTransferMarkUnavailable
		}
		if p.MarginMode != constant.MarginModeCross && p.MarginMode != constant.MarginModeIsolated {
			return decimal.Zero, constant.ErrSettlementInconsistent
		}
	}
	snapshot := append([]entity.Position(nil), positions...)
	risk := Assess(a, snapshot, rules)
	available := a.Available
	headroom := risk.Equity.Sub(a.Frozen).Sub(risk.Maintenance)
	cross := false
	for _, p := range snapshot {
		if p.MarginMode != constant.MarginModeCross {
			continue
		}
		cross = true
		if p.UnrealizedPnl.IsNegative() {
			available = available.Add(p.UnrealizedPnl)
		} else {
			headroom = headroom.Sub(p.UnrealizedPnl)
		}
	}
	if cross {
		// The liquidation condition is equity <= maintenance. Keep a strict
		// positive buffer even if equity lands exactly on the transfer step.
		available = decimal.Min(available, headroom.Sub(decimal.New(1, -constant.DecimalScale)))
	}
	return decimal.Max(decimal.Zero, decimal.Min(available, risk.Free)), nil
}
