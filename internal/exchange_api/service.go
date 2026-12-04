package exchange_api

import (
	"context"
	"my-go-exchange/internal/account"
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/mq"
	"uuid"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type Service struct {
	cfg *config.Config
	db  *gorm.DB
	bus *mq.Bus
}

// func (s *Service) PlaceOrder(memberID int64, req interface{}) (*entity.Order, error) {
// 	switch r := req.(type) {
// 	case PlacePerpetualOrderReq:
// 		return s.perpetual(memberID, r)
// 	case PlaceSpotOrderReq:
// 		return s.spot(memberID, r)
// 	default:
// 		return nil, ErrInvalidRequest
// 	}
// }

func (s *Service) Spot(memberID int64, req PlaceSpotOrderReq) (*entity.Order, error) {
	var inst entity.Instrument
	if err := s.db.Where("symbol = ?", req.Symbol).First(&inst).Error; err != nil {
		return nil, err
	}
	if inst.Type != "spot" {
		return nil, ErrInvalidRequest
	}
	price, err := decimal.NewFromString(req.Price)
	if err != nil {
		return nil, err
	}
	amount, err := decimal.NewFromString(req.Amount)
	if err != nil {
		return nil, err
	}
	order := &entity.Order{
		MemberID:       memberID,
		Symbol:         req.Symbol,
		InstrumentType: inst.Type,
		OrderSide:      req.OrderSide,
		OrderType:      req.OrderType,
		Price:          price,
	}
	// example: BTC/USDT, buy: base asset is BTC, quote is USDT
	if req.OrderSide == "buy" {
		order.QuoteAmount = amount
	} else {
		order.BaseAmount = amount
	}

	// save order and freeze funds
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if req.OrderSide == "buy" {
			if _, err := account.Freeze(tx, memberID, req.Symbol, order.QuoteAmount); err != nil {
				return err
			}
		} else {
			if _, err := account.Freeze(tx, memberID, req.Symbol, order.BaseAmount); err != nil {
				return err
			}
		}
		if err := tx.Create(order).Error; err != nil {
			return err
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return order, nil
}

func (s *Service) Perpetual(memberID int64, req PlacePerpetualOrderReq) (*entity.Order, error) {
	var inst entity.Instrument
	if err := s.db.Where("symbol = ?", req.Symbol).First(&inst).Error; err != nil {
		return nil, err
	}
	price, err := decimal.NewFromString(req.Price)
	if err != nil {
		return nil, err
	}
	// amount, err := decimal.NewFromString(req.Amount)
	// if err != nil {
	// 	return nil, err
	// }
	margin, err := decimal.NewFromString(req.Margin)
	if err != nil {
		return nil, err
	}
	leverage, err := decimal.NewFromString(req.Leverage)
	if err != nil {
		return nil, err
	}

	acc, err := account.LockAccount(s.db, memberID, inst.QuoteAsset)
	if err != nil {
		return nil, err
	}
	if acc.Available.LessThan(margin) {
		return nil, constant.ErrAccountInsufficientBalance
	}

	amount := margin.Mul(leverage)

	order := &entity.Order{
		OrderID:            uuid.New().String(),
		MemberID:           memberID,
		ClientID:           req.ClientID,
		Symbol:             req.Symbol,
		InstrumentType:     inst.Type,
		OrderSide:          req.OrderSide,
		OrderType:          req.OrderType,
		PositionSide:       req.PositionSide,
		PositionMarginMode: req.PositionMarginMode,
		Price:              price,
		QuoteAmount:        amount,
		Margin:             margin,
		Leverage:           leverage,
	}

	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if _, e := account.Freeze(tx, memberID, inst.QuoteAsset, margin); e != nil {
			return e
		}
		if e := tx.Create(order).Error; e != nil {
			return e
		}
		// if e := tx.Create(pos).Error; e != nil {
		// 	return e
		// }
		return nil
	}); err != nil {
		return nil, err
	}

	return order, nil
}

// CancelOrder 仅获取订单信息判断能否撤销，具体实现需要在 exchange 中，由 mq 传递信息
func (s *Service) CancelOrder(memberID int64, orderID string) error {
	var order entity.Order
	if err := s.db.Where("order_id = ? AND member_id = ?", orderID, memberID).First(&order).Error; err != nil {
		return err
	}
	if order.Status != constant.OrderStatusNew && order.Status != constant.OrderStatusPartial {
		return ErrInvalidRequest
	}
	order.Status = constant.OrderStatusCancelled
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if _, e := account.Unfreeze(tx, memberID, order.Symbol, order.QuoteAmount); e != nil {
			return e
		}
		if e := tx.Save(&order).Error; e != nil {
			return e
		}
		return nil
	}); err != nil {
		return err
	}
	return s.bus.Publish(context.Background(), TopicCancelOrder, order.Symbol, order)
}

// ListOpen symbol is optional
func (s *Service) ListOpen(memberID int64, symbol string) ([]entity.Order, error) {
	var orders []entity.Order
	query := s.db.Where("member_id = ? and status in ?", memberID, []string{constant.OrderStatusNew, constant.OrderStatusPartial})
	if symbol != "" {
		query = query.Where("symbol = ?", symbol)
	}
	if err := query.Order("time desc").Find(&orders).Error; err != nil {
		return nil, err
	}
	return orders, nil
}

func (s *Service) ListCancelled(memberID int64, symbol string) ([]entity.Order, error) {
	var orders []entity.Order
	query := s.db.Where("member_id = ? and status = ?", memberID, constant.OrderStatusCancelled)
	if symbol != "" {
		query = query.Where("symbol = ?", symbol)
	}
	if err := query.Order("time desc").Find(&orders).Error; err != nil {
		return nil, err
	}
	return orders, nil
}

// ListHistory orders, counts, error
func (s *Service) ListHistory(viisitorID int64, memberID int64, symbol string, page int, size int) ([]entity.Order, int64, error) {
	var orders []entity.Order
	var total int64
	query := s.db.Model(&entity.Order{}).Where("member_id = ?")
	if symbol != "" {
		query = query.Where("symbol = ?", symbol)
	}
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := query.Order("time desc").Offset((page - 1) * size).Limit(size).Find(&orders).Error; err != nil {
		return nil, 0, err
	}
	return orders, total, nil
}

// func (s *Service) ListSymbol

// func (s *Service) OrderDetail(memberID int64, orderID int64) (*entity.Order, error) {
// 	var order entity.Order
// 	if err := s.db.Where("id = ? AND member_id = ?", orderID, memberID).First(&order).Error; err != nil {
// 		return nil, err
// 	}
// 	return &order, nil
// }
