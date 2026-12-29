package exchange_api

import (
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/position"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Service) Perpetual(memberID int64, req PlacePerpetualOrderReq) (*entity.Order, error) {
	price, amount, err := parseLimit(memberID, req.ClientID, req.OrderType, req.OrderSide, req.Price, req.Amount)
	if err != nil {
		return nil, err
	}
	if req.IsSim || (req.PositionSide != constant.PositionSideLong && req.PositionSide != constant.PositionSideShort) ||
		(req.PositionMarginMode != constant.MarginModeCross && req.PositionMarginMode != constant.MarginModeIsolated) || !validNumber(req.Leverage) {
		return nil, ErrInvalidRequest
	}
	leverage, err := decimal.NewFromString(req.Leverage)
	if err != nil || leverage.LessThan(decimal.NewFromInt(1)) {
		return nil, ErrInvalidRequest
	}

	var order entity.Order
	err = s.db.Transaction(func(tx *gorm.DB) error {
		prior, err := lockClientOrder(tx, memberID, req.ClientID, req.IsSim)
		if err != nil {
			return err
		}
		if prior != nil && (prior.InstrumentType != constant.InstrumentTypePerpetual || prior.Symbol != req.Symbol ||
			prior.OrderSide != req.OrderSide || prior.PositionSide != req.PositionSide ||
			prior.PositionMarginMode != req.PositionMarginMode || !prior.Price.Equal(price) || !prior.Leverage.Equal(leverage)) {
			return ErrClientConflict
		}

		var instruments []entity.Instrument
		if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).
			Where("type = ?", constant.InstrumentTypePerpetual).
			Order("symbol").Find(&instruments).Error; err != nil {
			return err
		}
		insts := make(map[string]*entity.Instrument)
		for i := range instruments {
			insts[instruments[i].Symbol] = &instruments[i]
		}
		inst := insts[req.Symbol]
		if inst == nil || !inst.AmountStep.IsPositive() {
			return ErrInvalidRequest
		}
		switch req.AmountUnit {
		case "", constant.AmountUnitBase:
		case constant.AmountUnitQuote:
			amount, _ = amount.QuoRem(price, constant.DecimalScale)
			amount = amount.Sub(amount.Mod(inst.AmountStep))
		case constant.AmountUnitContract:
			amount = amount.Mul(inst.ContractMultiplier)
		default:
			return ErrInvalidRequest
		}
		if prior != nil {
			order = *prior
			if !order.BaseAmount.Equal(amount) {
				return ErrClientConflict
			}
			return nil
		}
		value := amount.Mul(price)
		rate := inst.BuyFeeRate
		if req.OrderSide == constant.OrderSideSell {
			rate = inst.SellFeeRate
		}
		if !s.cfg.Perpetual(req.Symbol) || !inst.Enable || !inst.EnableExchange || inst.SettleAsset != inst.QuoteAsset ||
			!inst.PriceTick.IsPositive() || !price.Mod(inst.PriceTick).IsZero() || !amount.Mod(inst.AmountStep).IsZero() ||
			!amount.IsPositive() || amount.LessThan(inst.MinVolume) || amount.GreaterThan(inst.MaxVolume) || leverage.GreaterThan(inst.MaxLeverage) ||
			!validNumber(amount.String()) || !validNumber(value.String()) || !inst.MaintenanceMarginRate.IsPositive() ||
			!leverage.Mul(inst.MaintenanceMarginRate.Add(rate)).LessThan(decimal.NewFromInt(1)) {
			return ErrInvalidRequest
		}
		if err := checkAssets(tx, inst.BaseAsset, inst.SettleAsset); err != nil {
			return err
		}
		var acc entity.Account
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("member_id = ? AND type = ? AND asset = ? AND NOT is_simulation", memberID, constant.AccountTypeContract, inst.SettleAsset).
			First(&acc).Error; err != nil {
			return err
		}
		if !acc.Enable {
			return ErrInvalidRequest
		}
		now := time.Now().UnixMilli()
		if !position.Fresh(inst, now) {
			return ErrMarkUnavailable
		}
		order = entity.Order{
			OrderID:            uuid.NewString(),
			MemberID:           memberID,
			AccountID:          acc.ID,
			ClientID:           req.ClientID,
			Symbol:             inst.Symbol,
			InstrumentType:     inst.Type,
			OrderType:          req.OrderType,
			OrderSide:          req.OrderSide,
			PositionSide:       req.PositionSide,
			PositionMarginMode: req.PositionMarginMode,
			Leverage:           leverage,
			FeeRate:            &rate,
			Price:              price,
			BaseAmount:         amount,
			QuoteAmount:        value,
			RemainAmount:       amount,
			Status:             constant.OrderStatusNew,
			CreatedAt:          now,
			UpdatedAt:          now,
		}
		if err := s.reservePerpetual(tx, &order, &acc, insts); err != nil {
			return err
		}
		return createOrder(tx, &order)
	})
	if err != nil {
		return nil, err
	}
	return &order, nil
}

func (s *Service) reservePerpetual(tx *gorm.DB, order *entity.Order, acc *entity.Account, insts map[string]*entity.Instrument) error {
	inst := insts[order.Symbol]
	now := order.CreatedAt
	var positions []entity.Position
	if err := tx.Where("account_id = ? AND amount <> 0", acc.ID).Find(&positions).Error; err != nil {
		return err
	}
	reducing := position.IsReduce(order)
	canClose := decimal.Zero
	for i := range positions {
		p := &positions[i]
		if !reducing && (!s.cfg.Perpetual(p.Symbol) || !position.Fresh(insts[p.Symbol], now)) {
			return ErrMarkUnavailable
		}
		if !reducing && p.MarginMode == constant.MarginModeIsolated {
			maintenance := position.Revalue(p, insts[p.Symbol])
			if p.Margin.Add(p.UnrealizedPnl).LessThanOrEqual(maintenance) {
				return ErrInvalidRequest
			}
		}
		if p.Liquidating && (!reducing || p.Symbol == order.Symbol) {
			return ErrInvalidRequest
		}
		if p.Symbol == order.Symbol && p.PositionSide == order.PositionSide {
			if p.MarginMode != order.PositionMarginMode || !p.Leverage.Equal(order.Leverage) {
				return constant.ErrPositionInvalidLeverage
			}
			canClose = p.Amount.Abs()
		}
	}
	// 下单和成交按账户加锁，撤单结算完成前仍占用可平数量。
	var active []entity.Order
	if err := tx.Where("account_id = ? AND symbol = ? AND position_side = ?", acc.ID, inst.Symbol, order.PositionSide).
		Where("status IN ?", []string{constant.OrderStatusNew, constant.OrderStatusPartial}).Find(&active).Error; err != nil {
		return err
	}
	for i := range active {
		o := &active[i]
		if o.PositionMarginMode != order.PositionMarginMode || !o.Leverage.Equal(order.Leverage) {
			return constant.ErrPositionInvalidLeverage
		}
		if position.IsReduce(o) != reducing {
			return ErrInvalidRequest
		}
		if reducing {
			canClose = canClose.Sub(o.RemainAmount)
		}
	}
	if reducing && order.BaseAmount.GreaterThan(canClose) {
		return constant.ErrPositionInsufficientAmount
	}
	reserve, err := position.Reserve(order)
	if err != nil || !validNumber(reserve.String()) {
		return ErrInvalidRequest
	}
	if !reducing {
		risk := position.Assess(acc, positions, insts)
		loss := order.Price.Sub(inst.MarkPrice)
		if order.PositionSide == constant.PositionSideShort {
			loss = loss.Neg()
		}
		order.Margin = position.MaxExecution(order).Mul(order.BaseAmount).DivRound(order.Leverage, constant.DecimalScale)
		initial := order.QuoteAmount.DivRound(order.Leverage, constant.DecimalScale)
		if initial.Sub(loss.Mul(order.BaseAmount)).LessThanOrEqual(inst.MarkPrice.Mul(order.BaseAmount).Mul(inst.MaintenanceMarginRate)) {
			return ErrInvalidRequest
		}
		if reserve.GreaterThan(risk.Free) {
			return constant.ErrAccountInsufficientBalance
		}
		if err := tx.Model(acc).UpdateColumns(map[string]any{
			"available":  acc.Available.Sub(reserve),
			"frozen":     acc.Frozen.Add(reserve),
			"updated_at": now,
		}).Error; err != nil {
			return err
		}
	}

	return nil
}
