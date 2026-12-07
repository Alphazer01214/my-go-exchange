package exchange_api

import (
	"context"
	"time"

	"my-go-exchange/internal/account"
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/mq"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type Service struct {
	cfg *config.Config
	db  *gorm.DB
	bus *mq.Bus
}

func (s *Service) Spot(memberID int64, req PlaceSpotOrderReq) (*entity.Order, error) {
	var inst entity.Instrument
	if err := s.db.Where("symbol = ?", req.Symbol).First(&inst).Error; err != nil {
		return nil, err
	}
	if inst.Type != constant.InstrumentTypeSpot || req.OrderType != constant.OrderTypeLimit {
		return nil, ErrInvalidRequest
	}
	if req.OrderSide != constant.OrderSideBuy && req.OrderSide != constant.OrderSideSell {
		return nil, ErrInvalidRequest
	}

	price, err := decimal.NewFromString(req.Price)
	if err != nil || !price.IsPositive() {
		return nil, ErrInvalidRequest
	}
	if inst.PriceTick.IsPositive() && !price.Mod(inst.PriceTick).IsZero() {
		return nil, ErrInvalidRequest
	}
	amount, err := decimal.NewFromString(req.Amount)
	if err != nil || !amount.IsPositive() {
		return nil, ErrInvalidRequest
	}

	baseAmount := amount
	quoteAmount := amount.Mul(price)
	freezeAsset := inst.BaseAsset
	freezeAmount := amount
	if req.OrderSide == constant.OrderSideBuy {
		baseAmount = amount.DivRound(price, 18)
		quoteAmount = amount
		freezeAsset = inst.QuoteAsset
	}
	baseAmount = baseAmount.Truncate(18)
	quoteAmount = quoteAmount.Truncate(18)
	if !baseAmount.IsPositive() ||
		(inst.MinVolume.IsPositive() && baseAmount.LessThan(inst.MinVolume)) ||
		(inst.MaxVolume.IsPositive() && baseAmount.GreaterThan(inst.MaxVolume)) {
		return nil, ErrInvalidRequest
	}

	now := time.Now().UnixMilli()
	order := &entity.Order{
		OrderID:        uuid.New().String(),
		MemberID:       memberID,
		ClientID:       req.ClientID,
		Symbol:         req.Symbol,
		InstrumentType: inst.Type,
		OrderSide:      req.OrderSide,
		OrderType:      req.OrderType,
		Price:          price,
		BaseAmount:     baseAmount,
		QuoteAmount:    quoteAmount,
		RemainAmount:   baseAmount,
		Status:         constant.OrderStatusNew,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	if err := s.db.Transaction(func(tx *gorm.DB) error {
		acc, err := account.LockAccount(tx, memberID, freezeAsset)
		if err != nil {
			return err
		}
		order.AccountID = acc.ID
		if _, err := account.Freeze(tx, memberID, freezeAsset, freezeAmount); err != nil {
			return err
		}
		return tx.Create(order).Error
	}); err != nil {
		return nil, err
	}

	if err := s.publish(constant.TopicPlaceOrder, order); err != nil {
		return nil, err
	}
	return order, nil
}

func (s *Service) Perpetual(memberID int64, req PlacePerpetualOrderReq) (*entity.Order, error) {
	var inst entity.Instrument
	if err := s.db.Where("symbol = ?", req.Symbol).First(&inst).Error; err != nil {
		return nil, err
	}
	if inst.Type != constant.InstrumentTypePerpetual || req.OrderType != constant.OrderTypeLimit {
		return nil, ErrInvalidRequest
	}
	if req.OrderSide != constant.OrderSideBuy && req.OrderSide != constant.OrderSideSell {
		return nil, ErrInvalidRequest
	}
	if req.PositionSide != constant.PositionSideLong && req.PositionSide != constant.PositionSideShort {
		return nil, ErrInvalidRequest
	}
	if req.PositionMarginMode != MarginModeIsolated && req.PositionMarginMode != MarginModeCross {
		return nil, ErrInvalidRequest
	}

	price, err := decimal.NewFromString(req.Price)
	if err != nil || !price.IsPositive() {
		return nil, ErrInvalidRequest
	}
	if inst.PriceTick.IsPositive() && !price.Mod(inst.PriceTick).IsZero() {
		return nil, ErrInvalidRequest
	}
	amount, err := decimal.NewFromString(req.Amount)
	if err != nil || !amount.IsPositive() {
		return nil, ErrInvalidRequest
	}
	leverage, err := decimal.NewFromString(req.Leverage)
	if err != nil || !leverage.IsPositive() {
		return nil, ErrInvalidRequest
	}
	if inst.MaxLeverage.IsPositive() && leverage.GreaterThan(inst.MaxLeverage) {
		return nil, ErrInvalidRequest
	}

	baseAmount := amount
	switch req.AmountUnit {
	case "", AmountUnitBase:
	case AmountUnitQuote:
		baseAmount = amount.DivRound(price, 18)
	case AmountUnitContract:
		if !inst.ContractMultiplier.IsPositive() {
			return nil, ErrInvalidRequest
		}
		baseAmount = amount.Mul(inst.ContractMultiplier)
	default:
		return nil, ErrInvalidRequest
	}
	baseAmount = baseAmount.Truncate(18)
	if !baseAmount.IsPositive() ||
		(inst.MinVolume.IsPositive() && baseAmount.LessThan(inst.MinVolume)) ||
		(inst.MaxVolume.IsPositive() && baseAmount.GreaterThan(inst.MaxVolume)) {
		return nil, ErrInvalidRequest
	}

	quoteAmount := baseAmount.Mul(price).Truncate(18)
	margin := quoteAmount.DivRound(leverage, 18).Truncate(18)
	if !margin.IsPositive() {
		return nil, ErrInvalidRequest
	}

	now := time.Now().UnixMilli()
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
		BaseAmount:         baseAmount,
		QuoteAmount:        quoteAmount,
		RemainAmount:       baseAmount,
		Margin:             margin,
		Leverage:           leverage,
		Status:             constant.OrderStatusNew,
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	if err := s.db.Transaction(func(tx *gorm.DB) error {
		acc, err := account.LockAccount(tx, memberID, inst.QuoteAsset)
		if err != nil {
			return err
		}
		order.AccountID = acc.ID
		if _, err := account.Freeze(tx, memberID, inst.QuoteAsset, margin); err != nil {
			return err
		}
		return tx.Create(order).Error
	}); err != nil {
		return nil, err
	}

	if err := s.publish(constant.TopicPlaceOrder, order); err != nil {
		return nil, err
	}
	return order, nil
}

// CancelOrder 撤销未成交/部分成交订单，按剩余冻结额度解冻。
func (s *Service) CancelOrder(memberID int64, orderID string) error {
	var order entity.Order
	if err := s.db.Where("order_id = ? AND member_id = ?", orderID, memberID).First(&order).Error; err != nil {
		return err
	}
	if order.Status != constant.OrderStatusNew && order.Status != constant.OrderStatusPartial {
		return ErrInvalidRequest
	}
	var inst entity.Instrument
	if err := s.db.Where("symbol = ?", order.Symbol).First(&inst).Error; err != nil {
		return err
	}

	asset := inst.QuoteAsset
	amount := decimal.Zero
	switch order.InstrumentType {
	case constant.InstrumentTypePerpetual:
		used := decimal.Zero
		if order.Leverage.IsPositive() {
			used = order.Turnover.Div(order.Leverage)
		}
		amount = order.Margin.Sub(used)
	case constant.InstrumentTypeSpot:
		if order.OrderSide == constant.OrderSideBuy {
			amount = order.QuoteAmount.Sub(order.Turnover)
		} else {
			asset = inst.BaseAsset
			amount = order.RemainAmount
		}
	default:
		return ErrInvalidRequest
	}
	if amount.IsNegative() {
		amount = decimal.Zero
	}

	if err := s.publish(constant.TopicCancelOrder, &order); err != nil {
		return err
	}

	now := time.Now().UnixMilli()
	return s.db.Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&entity.Order{}).
			Where("order_id = ? AND member_id = ? AND status IN ?", order.OrderID, memberID,
				[]string{constant.OrderStatusNew, constant.OrderStatusPartial}).
			Updates(map[string]interface{}{
				"status":       constant.OrderStatusCancelled,
				"updated_at":   now,
				"cancelled_at": now,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrInvalidRequest
		}
		if amount.IsPositive() {
			if _, err := account.Unfreeze(tx, memberID, asset, amount); err != nil {
				return err
			}
		}
		return nil
	})
}

// ListOpen symbol is optional
func (s *Service) ListOpen(memberID int64, symbol string) ([]entity.Order, error) {
	var orders []entity.Order
	query := s.db.Where("member_id = ? and status in ?", memberID, []string{constant.OrderStatusNew, constant.OrderStatusPartial})
	if symbol != "" {
		query = query.Where("symbol = ?", symbol)
	}
	if err := query.Order("created_at desc").Find(&orders).Error; err != nil {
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
	if err := query.Order("created_at desc").Find(&orders).Error; err != nil {
		return nil, err
	}
	return orders, nil
}

// ListHistory orders, counts, error
func (s *Service) ListHistory(visitorID int64, memberID int64, symbol string, page int, size int) ([]entity.Order, int64, error) {
	var orders []entity.Order
	var total int64
	query := s.db.Model(&entity.Order{}).Where("member_id = ?", memberID)
	if symbol != "" {
		query = query.Where("symbol = ?", symbol)
	}
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := query.Order("created_at desc").Offset((page - 1) * size).Limit(size).Find(&orders).Error; err != nil {
		return nil, 0, err
	}
	return orders, total, nil
}

func (s *Service) publish(topic string, order *entity.Order) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return s.bus.Publish(ctx, topic, order.Symbol, order)
}
