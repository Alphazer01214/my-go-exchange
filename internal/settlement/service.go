package settlement

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/mq"
	"my-go-exchange/internal/position"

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
	if len(s.cfg.Exchange.Indexes) > 0 {
		go s.bus.Consume(context.Background(), constant.GroupSettlementMark, constant.TopicQuote, s.handleMark)
		for _, source := range s.cfg.Exchange.Indexes {
			if s.cfg.SupportsSpot(source, false) {
				go s.bus.Consume(context.Background(), constant.GroupInternalMark, constant.TopicTrade, s.handleInternalMark)
				break
			}
		}
		go s.runRisk(context.Background())
	}
	go s.bus.Consume(context.Background(), constant.GroupSettlement, constant.TopicSimulationExecution, s.handleSimulation)
	go s.bus.Consume(context.Background(), constant.GroupSettlement, constant.TopicTrade, s.handleTrade)
	go s.bus.Consume(context.Background(), constant.GroupSettlement, constant.TopicCancelOrderSuccess, s.handleCancel)
}

func (s *Service) handleTrade(ctx context.Context, _, value interface{}) error {
	data := bytes.TrimSpace(value.([]byte))
	// Older engines sent both Order and []Order cancellations on trade.
	// They have no reliable final quantity. Leave them for reconciliation.
	var trades []entity.TradeEvent
	if len(data) > 0 && data[0] == '{' {
		var old entity.Order
		if json.Unmarshal(data, &old) == nil && old.OrderID != "" && old.Status == constant.OrderStatusCancelled {
			log.Printf("legacy cancellation on trade, reconcile order %s", old.OrderID)
			return nil
		}
	}
	if err := json.Unmarshal(data, &trades); err != nil {
		return err
	}
	if len(trades) > 0 && trades[0].TradeID == "" {
		var old []entity.Order
		if err := json.Unmarshal(data, &old); err != nil {
			return err
		}
		for _, o := range old {
			if o.OrderID == "" || o.Status != constant.OrderStatusCancelled {
				return constant.ErrSettlementInconsistent
			}
			log.Printf("legacy cancellation on trade, reconcile order %s", o.OrderID)
		}
		return nil
	}
	for i := range trades {
		tr := &trades[i]
		if err := s.processTrade(tr); err != nil {
			return fmt.Errorf("settle trade %s (%s, %s): %w", tr.TradeID, tr.BuyOrderID, tr.SellOrderID, err)
		}
		if err := s.notifyOrders(ctx, tr.Symbol, tr.BuyOrderID, tr.SellOrderID); err != nil {
			return err
		}
	}
	return nil
}

// A broker retry after a successful commit republishes the current snapshot.
func (s *Service) notifyOrders(ctx context.Context, symbol string, ids ...string) error {
	var orders []entity.Order
	if err := s.db.WithContext(ctx).Where("order_id IN ? AND symbol=? AND NOT is_simulation", ids, symbol).Order("id").Find(&orders).Error; err != nil {
		return err
	}
	if len(orders) == 0 {
		return nil
	}
	return s.bus.Publish(ctx, constant.TopicFillOrder, symbol, orders)
}

func (s *Service) processTrade(tr *entity.TradeEvent) error {
	if tr == nil || tr.TradeID == "" || tr.Symbol == "" || tr.BuyOrderID == "" || tr.SellOrderID == "" ||
		tr.BuyOrderID == tr.SellOrderID || tr.CreatedAt <= 0 || !tr.Amount.IsPositive() || !tr.Price.IsPositive() ||
		!tr.Turnover.IsPositive() || !tr.Price.Mul(tr.Amount).Round(constant.DecimalScale).Equal(tr.Turnover) {
		return constant.ErrSettlementInconsistent
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		var orders []entity.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("order_id IN ?", []string{tr.BuyOrderID, tr.SellOrderID}).
			Order("id").Find(&orders).Error; err != nil {
			return err
		}
		if len(orders) != 2 {
			return constant.ErrSettlementInconsistent
		}
		buy, sell := &orders[0], &orders[1]
		if buy.OrderID != tr.BuyOrderID {
			buy, sell = sell, buy
		}
		if buy.IsSimulation || sell.IsSimulation || buy.Symbol != tr.Symbol || sell.Symbol != tr.Symbol ||
			buy.OrderSide != constant.OrderSideBuy || sell.OrderSide != constant.OrderSideSell ||
			buy.InstrumentType != sell.InstrumentType {
			return constant.ErrSettlementInconsistent
		}
		// Check both legs before checking status: a replay can arrive after fill/cancel.
		var details []entity.TradeDetail
		if err := tx.Where("trade_id=?", tr.TradeID).Find(&details).Error; err != nil {
			return err
		}
		if len(details) > 0 {
			if len(details) != 2 {
				return constant.ErrSettlementInconsistent
			}
			for _, d := range details {
				if !((d.OrderID == buy.OrderID && d.OrderSide == buy.OrderSide) || (d.OrderID == sell.OrderID && d.OrderSide == sell.OrderSide)) ||
					d.Symbol != tr.Symbol || !d.Price.Equal(tr.Price) || !d.Amount.Equal(tr.Amount) ||
					!d.Turnover.Equal(tr.Turnover) || d.Timestamp != tr.CreatedAt {
					return constant.ErrSettlementInconsistent
				}
			}
			return nil
		}
		var inst entity.Instrument
		if err := tx.Where("symbol=? AND type=?", tr.Symbol, buy.InstrumentType).First(&inst).Error; err != nil {
			return err
		}
		if !validFill(buy, sell, tr) {
			return constant.ErrSettlementInconsistent
		}
		switch inst.Type {
		case constant.InstrumentTypeSpot:
			return settleSpot(tx, &inst, buy, sell, tr)
		case constant.InstrumentTypePerpetual:
			return settlePerpetual(tx, &inst, buy, sell, tr)
		default:
			return constant.ErrSettlementInconsistent
		}
	})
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

func activeInternal(o *entity.Order) bool {
	if o.IsSimulation || o.MemberID <= 0 || o.AccountID <= 0 || !o.RemainAmount.IsPositive() {
		return false
	}
	if o.Status != constant.OrderStatusNew && o.Status != constant.OrderStatusPartial {
		return false
	}
	return o.OrderType == constant.OrderTypeLimit ||
		(o.InstrumentType == constant.InstrumentTypePerpetual && o.OrderType == constant.OrderTypeLiquidation && position.IsReduce(o))
}

func validFill(buy, sell *entity.Order, tr *entity.TradeEvent) bool {
	if !activeInternal(buy) || !activeInternal(sell) || buy.MemberID == sell.MemberID {
		return false
	}
	if tr.Amount.GreaterThan(buy.RemainAmount) || tr.Amount.GreaterThan(sell.RemainAmount) ||
		tr.Price.GreaterThan(buy.Price) || tr.Price.LessThan(sell.Price) {
		return false
	}
	switch tr.MakerOrderID {
	case buy.OrderID:
		return tr.TakerOrderID == sell.OrderID && tr.Price.Equal(buy.Price)
	case sell.OrderID:
		return tr.TakerOrderID == buy.OrderID && tr.Price.Equal(sell.Price)
	default:
		return false
	}
}

// 现货和永续均已在计算原冻结额时验证费率快照。手续费按累计成交额计算增量。
func applyOrderFill(o *entity.Order, tr *entity.TradeEvent) decimal.Decimal {
	o.RemainAmount = o.RemainAmount.Sub(tr.Amount)
	o.Turnover = o.Turnover.Add(tr.Turnover)
	totalFee := o.Turnover.Mul(*o.FeeRate).Round(constant.DecimalScale)
	fee := totalFee.Sub(o.Fee)
	o.Fee = totalFee
	o.Status = constant.OrderStatusPartial
	o.UpdatedAt = max(o.UpdatedAt, tr.CreatedAt)
	if o.RemainAmount.IsZero() {
		o.Status = constant.OrderStatusFilled
		o.CompletedAt = o.UpdatedAt
	}
	return fee
}

func saveFill(tx *gorm.DB, o *entity.Order, tr *entity.TradeEvent, fee decimal.Decimal, paid *entity.Account) error {
	detail := entity.TradeDetail{
		TradeID:   tr.TradeID,
		OrderID:   o.OrderID,
		Symbol:    o.Symbol,
		OrderSide: o.OrderSide,
		Price:     tr.Price,
		Amount:    tr.Amount,
		Turnover:  tr.Turnover,
		Fee:       fee,
		Timestamp: tr.CreatedAt,
	}
	if err := tx.Create(&detail).Error; err != nil {
		return err
	}
	if err := finishCancel(tx, o, paid); err != nil {
		return err
	}
	return saveOrder(tx, o)
}

func saveAccount(tx *gorm.DB, a *entity.Account, ts int64) error {
	if a.Available.IsNegative() || a.Frozen.IsNegative() || a.Margin.IsNegative() ||
		!a.Balance.Equal(a.Available.Add(a.Frozen).Add(a.Margin)) {
		return constant.ErrSettlementInconsistent
	}
	return tx.Model(a).UpdateColumns(map[string]any{
		"available":  a.Available,
		"frozen":     a.Frozen,
		"balance":    a.Balance,
		"updated_at": max(a.UpdatedAt, ts),
	}).Error
}

func saveOrder(tx *gorm.DB, o *entity.Order) error {
	return tx.Model(o).Select(
		"remain_amount", "turnover", "fee", "updated_at",
		"status", "completed_at", "cancelled_at", "cancel_remain_amount",
	).UpdateColumns(o).Error
}
