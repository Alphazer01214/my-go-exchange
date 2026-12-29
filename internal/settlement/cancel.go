package settlement

import (
	"context"
	"encoding/json"
	"fmt"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/position"
	"my-go-exchange/internal/spot"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 撤单确认可能先于成交到达。保存最终余量，待成交入账后再解冻。
func (s *Service) handleCancel(ctx context.Context, _, value interface{}) error {
	var ev entity.CancelOrderEvent
	if err := json.Unmarshal(value.([]byte), &ev); err != nil {
		return err
	}
	if ev.OrderID == "" || !ev.RemainAmount.IsPositive() || ev.CancelledAt <= 0 {
		return constant.ErrSettlementInconsistent
	}
	var notify bool
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		o, err := lockOrder(tx, ev.OrderID)
		if err != nil {
			return err
		}
		if o.MemberID != ev.MemberID || o.Symbol != ev.Symbol || o.IsSimulation || (o.InstrumentType != constant.InstrumentTypeSpot && o.InstrumentType != constant.InstrumentTypePerpetual) {
			return constant.ErrSettlementInconsistent
		}
		if o.Status == constant.OrderStatusFilled {
			return nil
		}
		if o.CancelRemainAmount != nil && !ev.RemainAmount.Equal(*o.CancelRemainAmount) {
			return constant.ErrSettlementInconsistent
		}
		if o.Status == constant.OrderStatusCancelled {
			if !o.RemainAmount.Equal(ev.RemainAmount) {
				return constant.ErrSettlementInconsistent
			}
			notify = true
			return nil
		}
		if !activeInternal(o) || o.FeeRate == nil || ev.RemainAmount.GreaterThan(o.RemainAmount) {
			return constant.ErrSettlementInconsistent
		}
		var inst entity.Instrument
		if err := tx.Where("symbol=? AND type=?", o.Symbol, o.InstrumentType).First(&inst).Error; err != nil {
			return err
		}
		if inst.AmountStep.IsPositive() && !ev.RemainAmount.Mod(inst.AmountStep).IsZero() {
			return constant.ErrSettlementInconsistent
		}
		asset := inst.BaseAsset
		if o.OrderSide == constant.OrderSideBuy {
			asset = inst.QuoteAsset
		}
		kind := inst.Type
		if inst.Type == constant.InstrumentTypePerpetual {
			kind = constant.AccountTypeContract
			asset = inst.SettleAsset
		}
		var paid entity.Account
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND member_id = ?", o.AccountID, o.MemberID).
			Where("asset = ? AND type = ? AND NOT is_simulation", asset, kind).
			First(&paid).Error; err != nil {
			return err
		}
		if o.CancelRemainAmount == nil {
			o.CancelRemainAmount = &ev.RemainAmount
			o.CancelledAt = ev.CancelledAt
			o.UpdatedAt = max(o.UpdatedAt, ev.CancelledAt)
		}
		if err := finishCancel(tx, o, &paid); err != nil {
			return err
		}
		if o.Status == constant.OrderStatusCancelled {
			if err := saveAccount(tx, &paid, o.UpdatedAt); err != nil {
				return err
			}
			notify = true
		}
		return saveOrder(tx, o)
	})
	if err != nil || !notify {
		return err
	}
	return s.notifyOrders(ctx, ev.Symbol, ev.OrderID)
}

func finishCancel(tx *gorm.DB, o *entity.Order, paid *entity.Account) error {
	if o.CancelRemainAmount == nil {
		return nil
	}
	if o.RemainAmount.LessThan(*o.CancelRemainAmount) {
		return constant.ErrSettlementInconsistent
	}
	if o.RemainAmount.GreaterThan(*o.CancelRemainAmount) {
		return nil
	}
	var details []entity.TradeDetail
	if err := tx.Where("order_id=?", o.OrderID).Find(&details).Error; err != nil {
		return err
	}
	qty, turnover, fees := decimal.Zero, decimal.Zero, decimal.Zero
	for _, d := range details {
		qty = qty.Add(d.Amount)
		turnover = turnover.Add(d.Turnover)
		fees = fees.Add(d.Fee)
	}
	if !qty.Add(o.RemainAmount).Equal(o.BaseAmount) || !turnover.Equal(o.Turnover) || !fees.Equal(o.Fee) {
		return fmt.Errorf("%w: cancel totals for %s", constant.ErrSettlementInconsistent, o.OrderID)
	}
	reserve := spot.Reserve
	if o.InstrumentType == constant.InstrumentTypePerpetual {
		reserve = position.Reserve
	}
	release, err := reserve(o)
	if err != nil {
		return err
	}
	if paid.Frozen.LessThan(release) {
		return constant.ErrAccountInvalidFrozenAmount
	}
	paid.Frozen = paid.Frozen.Sub(release)
	paid.Available = paid.Available.Add(release)
	o.Status = constant.OrderStatusCancelled
	return nil
}
