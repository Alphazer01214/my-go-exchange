package settlement

import (
	"context"
	"encoding/json"
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/mq"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Service struct {
	db  *gorm.DB
	cfg *config.Config
	bus *mq.Bus
}

func NewService() *Service {
	return &Service{}
}

func (s *Service) Start() {
	s.bus.Consume(context.Background(), "exchange", constant.TopicTrade, s.handleTrade)
}

func (s *Service) handleTrade(_ context.Context, _, value []byte) error {
	var trades []entity.TradeEvent
	if err := json.Unmarshal(value, &trades); err != nil {
		return err
	}
	return nil

}

func (s *Service) processTrade(trade *entity.TradeEvent) error {
	var inst entity.Instrument
	if err := s.db.Where("symbol = ?", trade.Symbol).First(&inst).Error; err != nil {
		return err
	}

	return s.db.Transaction(func(tx *gorm.DB) error {
		var buy entity.Order
		var sell entity.Order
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

		return nil
	})

}
