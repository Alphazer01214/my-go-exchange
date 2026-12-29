package settlement

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"my-go-exchange/internal/account"
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Service) handleSimulation(ctx context.Context, key, value interface{}) error {
	data, ok := value.([]byte)
	if !ok {
		return errors.New("invalid simulation payload")
	}
	var ev entity.SimulationEvent
	err := json.Unmarshal(data, &ev)
	if err == nil {
		var order *entity.Order
		order, err = s.processSimulation(ctx, &ev)
		if err == nil {
			if order == nil {
				return nil
			}
			return s.bus.Publish(ctx, constant.TopicSimulationOrder, order.OrderID, []entity.Order{*order})
		}
		if !errors.Is(err, constant.ErrSettlementInconsistent) && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
	}
	// Preserve invalid executions for inspection without blocking unrelated orders.
	return s.bus.Publish(ctx, constant.TopicSimulationRejected, ev.OrderID, map[string]interface{}{
		"payload": string(data), "error": err.Error(),
	})
}

func (s *Service) processSimulation(ctx context.Context, ev *entity.SimulationEvent) (*entity.Order, error) {
	if ev == nil || ev.OrderID == "" || ev.TradeID == "" || ev.OrderSeq <= 0 || ev.Timestamp <= 0 ||
		!ev.Amount.IsPositive() || !ev.Amount.Equal(ev.Amount.Truncate(constant.DecimalScale)) ||
		(ev.EventType != constant.TopicSimulationEventFill && ev.EventType != constant.TopicSimulationEventCancel) {
		return nil, constant.ErrSettlementInconsistent
	}
	var result *entity.Order
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		o, err := lockOrder(tx, ev.OrderID)
		if err != nil {
			return err
		}
		if !o.IsSimulation || o.InstrumentType != constant.InstrumentTypeSpot || o.Symbol != ev.Symbol ||
			(o.OrderSide != constant.OrderSideBuy && o.OrderSide != constant.OrderSideSell) ||
			(o.OrderType != constant.OrderTypeLimit && o.OrderType != constant.OrderTypeMarket) ||
			o.SimulationFeeRate.IsNegative() || o.SimulationFeeRate.GreaterThan(decimal.NewFromInt(1)) {
			return constant.ErrSettlementInconsistent
		}
		// matching.Rest derives the same cursor from committed fill details.
		var fills int64
		if err := tx.Model(&entity.TradeDetail{}).Where("order_id = ?", o.OrderID).Count(&fills).Error; err != nil {
			return err
		}
		if ev.OrderSeq <= fills || (o.Status == constant.OrderStatusCancelled && ev.OrderSeq == fills+1 && ev.EventType == constant.TopicSimulationEventCancel) {
			// Re-deliver the latest snapshot if publishing failed after the commit.
			result = o
			return nil
		}
		if ev.OrderSeq != fills+1 || (o.Status != constant.OrderStatusNew && o.Status != constant.OrderStatusPartial) ||
			ev.Amount.GreaterThan(o.RemainAmount) {
			return fmt.Errorf("%w: order %s expects execution %d", constant.ErrSettlementInconsistent, o.OrderID, fills+1)
		}
		var inst entity.Instrument
		if err := tx.Where("symbol = ?", o.Symbol).First(&inst).Error; err != nil {
			return err
		}
		if inst.Type != o.InstrumentType || inst.BaseAsset == "" || inst.QuoteAsset == "" || inst.BaseAsset == inst.QuoteAsset {
			return constant.ErrSettlementInconsistent
		}
		if err := settleSimulation(tx, o, &inst, ev); err != nil {
			return err
		}
		o.UpdatedAt = ev.Timestamp
		if err := tx.Model(o).Select("remain_amount", "turnover", "fee", "status", "updated_at", "completed_at", "cancelled_at").Updates(o).Error; err != nil {
			return err
		}
		result = o
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// Buy fees are reserved at placement. Cumulative rounding avoids charging an
// extra unit of precision for each partial fill.
func simulationReserve(o *entity.Order) decimal.Decimal {
	if o.OrderSide == constant.OrderSideSell {
		return o.RemainAmount
	}
	if o.RemainAmount.IsZero() {
		return decimal.Zero
	}
	budget := o.QuoteAmount.Sub(o.Turnover)
	if o.OrderType == constant.OrderTypeLimit && o.Status == constant.OrderStatusPartial {
		budget = decimal.Min(budget, o.Price.Mul(o.RemainAmount).Round(constant.DecimalScale))
	}
	fees := o.Turnover.Add(budget).Mul(o.SimulationFeeRate).Round(constant.DecimalScale).Sub(o.Fee)
	return budget.Add(fees)
}

func settleSimulation(tx *gorm.DB, o *entity.Order, inst *entity.Instrument, ev *entity.SimulationEvent) error {
	buy := o.OrderSide == constant.OrderSideBuy
	spend, receive := inst.BaseAsset, inst.QuoteAsset
	if buy {
		spend, receive = receive, spend
	}
	reserve := simulationReserve(o)
	cancel := ev.EventType == constant.TopicSimulationEventCancel
	if cancel {
		if !ev.Amount.Equal(o.RemainAmount) || !ev.Price.IsZero() || !ev.Turnover.IsZero() {
			return constant.ErrSettlementInconsistent
		}
	} else {
		if !ev.Price.IsPositive() || !ev.Price.Equal(ev.Price.Truncate(constant.DecimalScale)) || !ev.Turnover.IsPositive() ||
			!ev.Price.Mul(ev.Amount).Round(constant.DecimalScale).Equal(ev.Turnover) ||
			(o.OrderType == constant.OrderTypeLimit && ((buy && ev.Price.GreaterThan(o.Price)) || (!buy && ev.Price.LessThan(o.Price)))) ||
			(inst.AmountStep.IsPositive() && !ev.Amount.Mod(inst.AmountStep).IsZero()) ||
			(buy && o.Turnover.Add(ev.Turnover).GreaterThan(o.QuoteAmount)) {
			return constant.ErrSettlementInconsistent
		}
	}
	// Create the receiving asset only for fills. Lock both assets in stable order
	// so simultaneous buys and sells cannot lock the same pair in reverse.
	assets := []string{spend}
	if !cancel {
		dest := entity.Account{
			MemberID: o.MemberID, Type: constant.InstrumentTypeSpot, Asset: receive,
			IsSimulation: true, Enable: true, CreatedAt: ev.Timestamp, UpdatedAt: ev.Timestamp,
		}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&dest).Error; err != nil {
			return err
		}
		assets = append(assets, receive)
	}
	spot := tx.Where("type = ?", constant.InstrumentTypeSpot).Session(&gorm.Session{})
	var accounts []entity.Account
	if err := spot.Clauses(clause.Locking{Strength: "UPDATE"}).Where("member_id = ? AND is_simulation = ? AND asset IN ?", o.MemberID, true, assets).Order("id ASC").Find(&accounts).Error; err != nil {
		return err
	}
	valid := false
	for _, a := range accounts {
		if a.Asset == spend && a.ID == o.AccountID && a.Frozen.GreaterThanOrEqual(reserve) {
			valid = true
		}
	}
	if !valid || len(accounts) != len(assets) || reserve.IsNegative() {
		return constant.ErrSettlementInconsistent
	}
	if cancel {
		o.Status = constant.OrderStatusCancelled
		o.CancelledAt = ev.Timestamp
		_, err := account.Unfreeze(spot, o.MemberID, spend, true, reserve)
		return err
	}

	o.RemainAmount = o.RemainAmount.Sub(ev.Amount)
	o.Turnover = o.Turnover.Add(ev.Turnover)
	fee := o.Turnover.Mul(o.SimulationFeeRate).Round(constant.DecimalScale).Sub(o.Fee)
	o.Fee = o.Fee.Add(fee)
	o.Status = constant.OrderStatusPartial
	if o.RemainAmount.IsZero() {
		o.Status = constant.OrderStatusFilled
		o.CompletedAt = ev.Timestamp
	}
	debit, credit := ev.Amount, ev.Turnover.Sub(fee)
	if buy {
		debit, credit = ev.Turnover.Add(fee), ev.Amount
	}
	refund := reserve.Sub(debit).Sub(simulationReserve(o))
	if fee.IsNegative() || refund.IsNegative() || credit.IsNegative() {
		return constant.ErrSettlementInconsistent
	}
	detail := entity.TradeDetail{
		TradeID: ev.TradeID, OrderID: o.OrderID, Symbol: o.Symbol, OrderSide: o.OrderSide,
		Price: ev.Price, Amount: ev.Amount, Turnover: ev.Turnover, Fee: fee, Timestamp: ev.Timestamp,
	}
	inserted := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&detail)
	if inserted.Error != nil {
		return inserted.Error
	}
	if inserted.RowsAffected != 1 {
		return constant.ErrSettlementInconsistent
	}
	paid, err := account.DecreaseFrozen(spot, o.MemberID, spend, true, debit)
	if err != nil {
		return err
	}
	if refund.IsPositive() {
		if _, err := account.Unfreeze(spot, o.MemberID, spend, true, refund); err != nil {
			return err
		}
	}
	received, err := account.IncreaseBalance(spot, o.MemberID, receive, true, credit)
	if err != nil {
		return err
	}
	// Signed balance changes already include the fee, charged in quote currency.
	for _, entry := range []struct {
		acc   *entity.Account
		delta decimal.Decimal
	}{{paid, debit.Neg()}, {received, credit}} {
		line := entity.Transaction{MemberID: o.MemberID, AccountID: entry.acc.ID, Asset: entry.acc.Asset, TxType: constant.TxTypeExchange,
			Amount: entry.delta, Balance: entry.acc.Balance, Status: constant.TxStatusCompleted, Message: ev.TradeID, CreatedAt: ev.Timestamp}
		if line.Asset == inst.QuoteAsset {
			line.Fee = fee
		}
		if err := tx.Create(&line).Error; err != nil {
			return err
		}
	}
	return nil
}
