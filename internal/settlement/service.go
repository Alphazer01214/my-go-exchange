package settlement

import (
	"context"
	"encoding/json"
	"my-go-exchange/internal/account"
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/mq"
	"my-go-exchange/internal/position"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Service struct {
	db  *gorm.DB
	cfg *config.Config
	bus *mq.Bus
}

func NewService(db *gorm.DB, cfg *config.Config, bus *mq.Bus) *Service {
	return &Service{db: db, cfg: cfg, bus: bus}
}

func (s *Service) Start() {
	go s.bus.Consume(context.Background(), "exchange", constant.TopicSimulationExecution, s.handleSimulation)
	go s.bus.Consume(context.Background(), "exchange", constant.TopicTrade, s.handleTrade)
	go s.bus.Consume(context.Background(), "exchange", constant.TopicCancelOrder, s.handleCancel)
}

func (s *Service) handleTrade(_ context.Context, _, value interface{}) error {
	data := value.([]byte)
	var trades []entity.TradeEvent
	if err := json.Unmarshal(data, &trades); err != nil {
		return err
	}
	for i := range trades {
		if err := s.processTrade(&trades[i]); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) handleCancel(_ context.Context, _, value interface{}) error {
	data := value.([]byte)
	var o entity.Order
	if err := json.Unmarshal(data, &o); err != nil {
		return err
	}
	if o.IsSimulation {
		return nil
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		order, err := lockOrder(tx, o.OrderID)
		if err != nil {
			return err
		}
		if order.IsSimulation || (order.Status != constant.OrderStatusNew && order.Status != constant.OrderStatusPartial) {
			// if order is not trading, then ignore
			return nil
		}
		// 由于一个 order 对应多个交易事件，以交易详情之和作为撤单依据
		var trades []*entity.TradeDetail
		var amount decimal.Decimal // traded
		var turnover decimal.Decimal
		if err := tx.Where("order_id = ?", order.OrderID).Find(&trades).Error; err != nil {
			return err
		}
		for _, trade := range trades {
			amount = amount.Add(trade.Amount)
			turnover = turnover.Add(trade.Turnover)
		}
		order.RemainAmount = order.RemainAmount.Sub(amount)
		order.Turnover = turnover
		order.Status = constant.OrderStatusCancelled
		order.UpdatedAt = time.Now().UnixMilli()
		if err := tx.Model(&entity.Order{}).Where("order_id = ?", order.OrderID).Updates(map[string]interface{}{
			"remain_amount": order.RemainAmount,
			"turnover":      order.Turnover,
			"status":        order.Status,
			"updated_at":    order.UpdatedAt,
		}).Error; err != nil {
			return err
		}

		// 解冻未成交部分对应的冻结资金
		return s.settleCancel(tx, order)
	})
}

func (s *Service) processTrade(trade *entity.TradeEvent) error {
	var inst entity.Instrument
	if err := s.db.Where("symbol = ?", trade.Symbol).First(&inst).Error; err != nil {
		return err
	}

	return s.db.Transaction(func(tx *gorm.DB) error {
		var buy entity.Order
		var sell entity.Order
		var inst entity.Instrument
		// lock and get Order
		if err := tx.Clauses(clause.Locking{
			Strength: "update",
		}).Where("order_id = ?", trade.BuyOrderID).First(&buy).Error; err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{
			Strength: "update",
		}).Where("order_id = ?", trade.SellOrderID).First(&sell).Error; err != nil {
			return err
		}
		if buy.IsSimulation || sell.IsSimulation {
			return constant.ErrSettlementInconsistent
		}
		if err := tx.Where("symbol = ?", trade.Symbol).First(&inst).Error; err != nil {
			return err
		}

		// TODO if the order is not at final state, then warn

		// idempotent
		buyFee := trade.Turnover.Mul(inst.BuyFeeRate)
		sellFee := trade.Turnover.Mul(inst.SellFeeRate)
		buyDetail := &entity.TradeDetail{
			TradeID:   trade.TradeID,
			OrderID:   buy.OrderID,
			Symbol:    trade.Symbol,
			OrderSide: buy.OrderSide,
			Price:     trade.Price,
			Amount:    trade.Amount,
			Turnover:  trade.Turnover,
			Fee:       buyFee,
			Timestamp: trade.CreatedAt,
		}
		sellDetail := &entity.TradeDetail{
			TradeID:   trade.TradeID,
			OrderID:   sell.OrderID,
			Symbol:    trade.Symbol,
			OrderSide: sell.OrderSide,
			Price:     trade.Price,
			Amount:    trade.Amount,
			Turnover:  trade.Turnover,
			Fee:       sellFee,
			Timestamp: trade.CreatedAt,
		}
		if res := tx.Clauses(clause.OnConflict{
			DoNothing: true,
		}).Create(buyDetail); res.Error != nil {
			return res.Error
		} else if res.RowsAffected == 0 {
			// already exists
			return nil
		}
		if res := tx.Clauses(clause.OnConflict{
			DoNothing: true,
		}).Create(sellDetail); res.Error != nil {
			return res.Error
		} else if res.RowsAffected == 0 {
			// 前面插入成功，但现在不行，说明出现错误
			return constant.ErrSettlementInconsistent
		}

		// settle
		buy.Turnover = buy.Turnover.Add(trade.Turnover)
		buy.Fee = buy.Fee.Add(buyFee)
		buy.UpdatedAt = time.Now().UnixMilli()
		sell.Turnover = sell.Turnover.Add(trade.Turnover)
		sell.Fee = sell.Fee.Add(sellFee)
		sell.UpdatedAt = time.Now().UnixMilli()
		// update order status
		if err := tx.Model(&entity.Order{}).Where("order_id = ?", buy.OrderID).Updates(map[string]interface{}{
			"turnover":   buy.Turnover,
			"fee":        buy.Fee,
			"updated_at": buy.UpdatedAt,
		}).Error; err != nil {
			return err
		}
		if err := tx.Model(&entity.Order{}).Where("order_id = ?", sell.OrderID).Updates(map[string]interface{}{
			"turnover":   sell.Turnover,
			"fee":        sell.Fee,
			"updated_at": sell.UpdatedAt,
		}).Error; err != nil {
			return err
		}

		// settle account
		switch inst.Type {
		case constant.InstrumentTypeSpot:
			if err := s.settleSpot(tx, &inst, &buy, &sell, trade); err != nil {
				return err
			}
		case constant.InstrumentTypePerpetual:
			if err := s.settlePerpetual(tx, &inst, &buy, &sell, trade); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) settlePerpetual(tx *gorm.DB, inst *entity.Instrument, buy, sell *entity.Order, trade *entity.TradeEvent) error {
	for _, order := range []*entity.Order{buy, sell} {
		if !order.Leverage.IsPositive() || !order.BaseAmount.IsPositive() {
			return constant.ErrInvalidNumber
		}
		acc, err := account.LockAccount(tx, order.MemberID, inst.QuoteAsset, false)
		if err != nil {
			return err
		}

		reduce := order.PositionSide == constant.PositionSideLong && order.OrderSide == constant.OrderSideSell ||
			order.PositionSide == constant.PositionSideShort && order.OrderSide == constant.OrderSideBuy

		if !reduce {
			// 开仓：订单预留保证金转已用保证金，多退少补
			required := trade.Turnover.Div(order.Leverage)
			reserved := order.Margin.Mul(trade.Amount).Div(order.BaseAmount)
			if reserved.GreaterThan(acc.Frozen) {
				reserved = acc.Frozen
			}
			acc.Frozen = acc.Frozen.Sub(reserved)
			acc.Margin = acc.Margin.Add(required)
			acc.Available = acc.Available.Add(reserved.Sub(required))
		} else {
			pos, err := position.LockPosition(tx, order.AccountID, order.Symbol, order.PositionSide)
			if err != nil {
				return err
			}
			if pos == nil || pos.Amount.IsZero() || pos.Amount.Abs().LessThan(trade.Amount) {
				return constant.ErrPositionInsufficientAmount
			}

			// 订单预留保证金按成交比例退回可用
			releaseOrder := order.Margin.Mul(trade.Amount).Div(order.BaseAmount)
			if releaseOrder.GreaterThan(acc.Frozen) {
				releaseOrder = acc.Frozen
			}
			// 仓位保证金按平仓比例退回可用
			releasePos := pos.Margin.Mul(trade.Amount).Div(pos.Amount.Abs())
			// 已实现盈亏计入余额
			pnl := pos.EntryPrice.Sub(trade.Price).Mul(trade.Amount)
			if pos.PositionSide == constant.PositionSideLong {
				pnl = trade.Price.Sub(pos.EntryPrice).Mul(trade.Amount)
			}

			acc.Frozen = acc.Frozen.Sub(releaseOrder)
			acc.Margin = acc.Margin.Sub(releasePos)
			acc.Available = acc.Available.Add(releaseOrder.Add(releasePos).Add(pnl))
			acc.Balance = acc.Balance.Add(pnl)
		}

		// 手续费从可用余额扣；TradeEvent 没有 maker/taker 标记，暂按买卖方向费率
		fee := trade.Turnover.Mul(inst.BuyFeeRate)
		if order.OrderSide == constant.OrderSideSell {
			fee = trade.Turnover.Mul(inst.SellFeeRate)
		}
		acc.Balance = acc.Balance.Sub(fee)
		acc.Available = acc.Available.Sub(fee)

		if err := tx.Model(acc).Updates(map[string]interface{}{
			"balance":   acc.Balance,
			"available": acc.Available,
			"frozen":    acc.Frozen,
			"margin":    acc.Margin,
		}).Error; err != nil {
			return err
		}
		if _, err := position.Fill(tx, order, trade); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) settleSpot(tx *gorm.DB, inst *entity.Instrument, buy, sell *entity.Order, trade *entity.TradeEvent) error {
	buyFee := trade.Turnover.Mul(inst.BuyFeeRate)
	sellFee := trade.Turnover.Mul(inst.SellFeeRate)

	// 买方：冻结的计价资产支付成交额，收到标的资产，手续费从计价资产可用余额扣
	if _, err := account.DecreaseFrozen(tx, buy.MemberID, inst.QuoteAsset, false, trade.Turnover); err != nil {
		return err
	}
	if _, err := account.IncreaseBalance(tx, buy.MemberID, inst.BaseAsset, false, trade.Amount); err != nil {
		return err
	}
	if _, err := account.DecreaseBalance(tx, buy.MemberID, inst.QuoteAsset, false, buyFee); err != nil {
		return err
	}

	// 卖方：冻结的标的资产支付成交数量，收到扣除手续费后的计价资产
	if _, err := account.DecreaseFrozen(tx, sell.MemberID, inst.BaseAsset, false, trade.Amount); err != nil {
		return err
	}
	if _, err := account.IncreaseBalance(tx, sell.MemberID, inst.QuoteAsset, false, trade.Turnover.Sub(sellFee)); err != nil {
		return err
	}
	return nil
}

// settleCancel 撤单结算
func (s *Service) settleCancel(tx *gorm.DB, order *entity.Order) error {
	if order.Status != constant.OrderStatusCancelled {
		return nil
	}
	var inst entity.Instrument
	if err := tx.Where("symbol = ?", order.Symbol).First(&inst).Error; err != nil {
		return err
	}

	asset := inst.QuoteAsset
	amount := decimal.Zero
	switch order.InstrumentType {
	case constant.InstrumentTypePerpetual:
		if !order.BaseAmount.IsPositive() {
			return constant.ErrInvalidNumber
		}
		amount = order.Margin.Mul(order.RemainAmount).Div(order.BaseAmount)
	case constant.InstrumentTypeSpot:
		if order.OrderSide == constant.OrderSideBuy {
			// 买方下单冻结计价资产，按成交额解冻剩余
			amount = order.QuoteAmount.Sub(order.Turnover)
		} else {
			// 卖方下单冻结标的资产，按成交量解冻剩余
			asset = inst.BaseAsset
			amount = order.RemainAmount
		}
	default:
		return constant.ErrSettlementInconsistent
	}

	if amount.IsNegative() {
		amount = decimal.Zero
	}
	if !amount.IsPositive() {
		return nil
	}
	_, err := account.Unfreeze(tx, order.MemberID, asset, false, amount)
	return err
}

func lockOrder(tx *gorm.DB, orderID string) (*entity.Order, error) {
	var order entity.Order
	if err := tx.Clauses(clause.Locking{
		Strength: "update",
	}).Where("order_id = ?", orderID).First(&order).Error; err != nil {
		return nil, err
	}
	return &order, nil
}
