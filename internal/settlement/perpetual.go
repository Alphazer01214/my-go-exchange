package settlement

import (
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/position"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func settlePerpetual(tx *gorm.DB, inst *entity.Instrument, buy, sell *entity.Order, tr *entity.TradeEvent) error {
	if inst.QuoteAsset != inst.SettleAsset || !inst.AmountStep.IsPositive() || !inst.PriceTick.IsPositive() ||
		!tr.Amount.Mod(inst.AmountStep).IsZero() || !tr.Price.Mod(inst.PriceTick).IsZero() ||
		(!position.IsReduce(sell) && tr.Price.GreaterThan(position.MaxExecution(sell))) {
		return constant.ErrSettlementInconsistent
	}
	var accounts []entity.Account
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id IN ?", []int64{buy.AccountID, sell.AccountID}).
		Where("type = ? AND asset = ? AND NOT is_simulation", constant.AccountTypeContract, inst.SettleAsset).
		Order("id").Find(&accounts).Error; err != nil {
		return err
	}
	if len(accounts) != 2 {
		return constant.ErrSettlementInconsistent
	}
	for i := range accounts {
		a := &accounts[i]
		o := buy
		if a.ID == sell.AccountID {
			o = sell
		}
		if a.MemberID != o.MemberID {
			return constant.ErrSettlementInconsistent
		}
		if err := applyPerpetualFill(tx, inst, o, tr, a); err != nil {
			return err
		}
	}
	return nil
}

func applyPerpetualFill(tx *gorm.DB, inst *entity.Instrument, o *entity.Order, tr *entity.TradeEvent, a *entity.Account) error {
	oldDeficit := a.Deficit
	before, err := position.Reserve(o)
	if err != nil {
		return err
	}
	if a.Frozen.LessThan(before) {
		return constant.ErrAccountInvalidFrozenAmount
	}
	p, err := position.LockPosition(tx, a.ID, o.Symbol, o.PositionSide)
	if err != nil {
		return err
	}
	if o.OrderType == constant.OrderTypeLiquidation && (p == nil || !p.Liquidating) {
		return constant.ErrSettlementInconsistent
	}
	oldMargin, oldPnl := decimal.Zero, decimal.Zero
	if p != nil {
		if !p.Amount.IsZero() && p.MarginMode != o.PositionMarginMode {
			return constant.ErrSettlementInconsistent
		}
		oldMargin, oldPnl = p.Margin, p.RealizedPnl
	}
	p, err = position.FillLocked(tx, p, o, tr)
	if err != nil {
		return err
	}
	position.Revalue(p, inst)
	if err := tx.Model(p).Select("mark_price", "liquidation_price", "unrealized_pnl").UpdateColumns(p).Error; err != nil {
		return err
	}
	fee := applyOrderFill(o, tr)
	after, err := position.Reserve(o)
	if err != nil {
		return err
	}
	released := before.Sub(after)
	marginDelta := p.Margin.Sub(oldMargin)
	net := p.RealizedPnl.Sub(oldPnl).Sub(fee)
	a.Frozen = a.Frozen.Sub(released)
	a.Margin = a.Margin.Add(marginDelta)
	change := released.Sub(marginDelta).Add(net)
	// An isolated loss cannot spend a different position's collateral.
	if position.IsReduce(o) && p.MarginMode == constant.MarginModeIsolated && change.IsNegative() {
		a.Deficit = a.Deficit.Sub(change)
	} else {
		a.Available = a.Available.Add(change)
	}
	if err := saveFill(tx, o, tr, fee, a); err != nil {
		return err
	}
	kind := constant.TxTypePerpetual
	if o.OrderType == constant.OrderTypeLiquidation {
		kind = constant.TxTypeLiquidation
	}
	return postContract(tx, a, kind, tr.TradeID, net, fee, oldDeficit, tr.CreatedAt)
}

// Net equity changes by delta even if a gap exceeds posted collateral.
// Record the uncovered amount explicitly; do not borrow frozen spot funds.
func postContract(tx *gorm.DB, a *entity.Account, kind, key string, delta, fee, oldDeficit decimal.Decimal, ts int64) error {
	if a.Available.IsNegative() {
		a.Deficit = a.Deficit.Sub(a.Available)
		a.Available = decimal.Zero
	}
	total := a.Available.Add(a.Margin).Add(a.Frozen)
	if a.Margin.IsNegative() || a.Frozen.IsNegative() || a.Deficit.IsNegative() || !total.Sub(a.Deficit).Equal(a.Balance.Sub(oldDeficit).Add(delta)) {
		return constant.ErrSettlementInconsistent
	}
	a.Balance = total
	a.UpdatedAt = max(ts, a.UpdatedAt)
	if err := tx.Model(a).Select("available", "balance", "frozen", "margin", "deficit", "updated_at").UpdateColumns(a).Error; err != nil {
		return err
	}
	return tx.Create(&entity.Transaction{MemberID: a.MemberID, AccountID: a.ID, Asset: a.Asset, TxType: kind,
		Amount: delta, Fee: fee, Balance: total, Message: key, Status: constant.TxStatusCompleted, CreatedAt: ts}).Error
}
