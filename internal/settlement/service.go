package settlement

import (
	"context"
	"encoding/json"
	"errors"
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

func NewService() *Service {
	return &Service{}
}

func (s *Service) Start() {
	go s.bus.Consume(context.Background(), "exchange", constant.TopicTrade, s.handleTrade)
}

func (s *Service) handleTrade(_ context.Context, _, value interface{}) error {
	data := value.([]byte)
	var trades []entity.TradeEvent
	if err := json.Unmarshal(data, &trades); err != nil {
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
		// spot
		if inst.Type == "spot" {

		}

		// perpetual
		if inst.Type == "perpetual" {
			buyerPosition, err := position.LockPosition(tx, buy.AccountID, buy.Symbol, buy.PositionSide)
			if err != nil {
				return err
			}
			sellerPosition, err := position.LockPosition(tx, sell.AccountID, sell.Symbol, sell.PositionSide)
			if err != nil {
				return err
			}
			// buy
			// open
			if buyerPosition == nil {
				buyerPosition = &entity.Position{
					AccountID:    buy.AccountID,
					Symbol:       buy.Symbol,
					PositionSide: buy.PositionSide,
					Amount:       trade.Amount,
					EntryPrice:   trade.Price,
					Margin:       buy.QuoteAmount.Div(buy.Leverage),
					Leverage:     buy.Leverage,
				}
			}
			// add
			if buyerPosition.PositionSide == buy.PositionSide {
				buyerPosition.EntryPrice = buyerPosition.EntryPrice.Mul(buyerPosition.Amount).Add(trade.Price.Mul(trade.Amount)).Div(trade.Amount.Add(buyerPosition.Amount))
				buyerPosition.Amount = buyerPosition.Amount.Add(trade.Amount)
				buyerPosition.Margin = buyerPosition.Margin.Add(buy.QuoteAmount.Div(buy.Leverage))
			}
			// close
			if buyerPosition.PositionSide != buy.PositionSide {
				if buyerPosition.Amount.LessThan(trade.Amount) {
					return errors.New("insuffician amount")
				}
				buyerPosition.Amount = buyerPosition.Amount.Sub(trade.Amount)
				if buyerPosition.Amount.IsZero() {
					buyerPosition.EntryPrice = decimal.Zero
				}
			}
			// sell
			// open
			if sellerPosition == nil {
				sellerPosition = &entity.Position{
					AccountID:    sell.AccountID,
					Symbol:       sell.Symbol,
					PositionSide: sell.PositionSide,
					Amount:       trade.Amount,
					EntryPrice:   trade.Price,
					Margin:       sell.QuoteAmount.Div(sell.Leverage),
					Leverage:     sell.Leverage,
				}
			}
			// add
			if sellerPosition.PositionSide == sell.PositionSide {
				sellerPosition.EntryPrice = sellerPosition.EntryPrice.Mul(sellerPosition.Amount).Add(trade.Price.Mul(trade.Amount)).Div(trade.Amount.Add(sellerPosition.Amount))
				sellerPosition.Amount = sellerPosition.Amount.Add(trade.Amount)
				sellerPosition.Margin = sellerPosition.Margin.Add(sell.QuoteAmount.Div(sell.Leverage))
			}
			// close
			if sellerPosition.PositionSide != sell.PositionSide {
				if sellerPosition.Amount.LessThan(trade.Amount) {
					return errors.New("insuffician amount")
				}
				sellerPosition.Amount = sellerPosition.Amount.Sub(trade.Amount)
				if sellerPosition.Amount.IsZero() {
					sellerPosition.EntryPrice = decimal.Zero
				}
			}
			if err := tx.Save(buyerPosition).Error; err != nil {
				return err
			}
			if err := tx.Save(sellerPosition).Error; err != nil {
				return err
			}

		}

		return nil
	})
}

// func (s *Service) processPerpetual(trade *entity.TradeEvent) error {

// }
