package exchange_api

import (
	"context"
	"fmt"
	"regexp"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/config"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Publisher interface {
	Publish(context.Context, string, string, interface{}) error
}

type Service struct {
	cfg *config.Config
	db  *gorm.DB
	bus Publisher
}

func NewService(db *gorm.DB, cfg *config.Config, bus Publisher) *Service {
	return &Service{
		cfg: cfg,
		db:  db,
		bus: bus,
	}
}

var number = regexp.MustCompile(fmt.Sprintf(constant.OrderNumberPattern, constant.IntegerDigits, constant.DecimalScale))

func validNumber(raw string) bool { return number.MatchString(raw) }

func parseLimit(memberID, clientID int64, orderType, side, rawPrice, rawAmount string) (decimal.Decimal, decimal.Decimal, error) {
	if memberID <= 0 || clientID <= 0 || clientID > constant.MaxClientID || orderType != constant.OrderTypeLimit ||
		(side != constant.OrderSideBuy && side != constant.OrderSideSell) || !validNumber(rawPrice) || !validNumber(rawAmount) {
		return decimal.Zero, decimal.Zero, ErrInvalidRequest
	}
	price, err := decimal.NewFromString(rawPrice)
	if err != nil || !price.IsPositive() {
		return decimal.Zero, decimal.Zero, ErrInvalidRequest
	}
	amount, err := decimal.NewFromString(rawAmount)
	if err != nil || !amount.IsPositive() {
		return decimal.Zero, decimal.Zero, ErrInvalidRequest
	}
	return price, amount, nil
}

// 现货和永续共用同一会员、同一环境下的 client_id。先锁会员，防止并发请求重复冻结。
func lockClientOrder(tx *gorm.DB, memberID, clientID int64, isSim bool) (*entity.Order, error) {
	var owner entity.Member
	if err := tx.Select("id").Clauses(clause.Locking{Strength: "UPDATE"}).First(&owner, memberID).Error; err != nil {
		return nil, err
	}
	var order entity.Order
	prior := tx.Where("member_id = ? AND client_id = ? AND is_simulation = ?", memberID, clientID, isSim).Limit(1).Find(&order)
	if prior.Error != nil || prior.RowsAffected == 0 {
		return nil, prior.Error
	}
	return &order, nil
}

func checkAssets(tx *gorm.DB, base, quote string) error {
	var count int64
	if err := tx.Model(&entity.Asset{}).Where("symbol IN ? AND enabled", []string{base, quote}).Count(&count).Error; err != nil {
		return err
	}
	if count != 2 {
		return ErrInvalidRequest
	}
	return nil
}

func createOrder(tx *gorm.DB, order *entity.Order) error {
	if err := tx.Create(order).Error; err != nil {
		return err
	}
	return enqueue(tx, order.OrderID, constant.TopicPlaceOrder)
}

// CancelOrder 只受理撤单，资金由结算服务解冻。
func (s *Service) CancelOrder(memberID int64, orderID string) error {
	return s.requestCancel(memberID, orderID, nil)
}

func (s *Service) requestCancel(memberID int64, orderID string, isSim *bool) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var o entity.Order
		q := memberOrders(tx, memberID).Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_id = ?", orderID)
		if isSim != nil {
			q = q.Where("is_simulation = ?", *isSim)
		}
		if err := q.First(&o).Error; err != nil {
			return err
		}
		if o.OrderType == constant.OrderTypeLiquidation {
			return ErrInvalidRequest
		}
		if o.Status == constant.OrderStatusCancelled || o.CancelRemainAmount != nil {
			return nil
		}
		if o.Status != constant.OrderStatusNew && o.Status != constant.OrderStatusPartial {
			return ErrInvalidRequest
		}
		if !o.IsSimulation && o.FeeRate == nil {
			return ErrLegacyReserve
		}
		return enqueue(tx, o.OrderID, constant.TopicCancelOrder)
	})
}

func (s *Service) CancelAll(memberID int64, symbol string, isSim bool) ([]string, error) {
	var ids []string
	err := s.db.Transaction(func(tx *gorm.DB) error {
		err := memberOrders(tx, memberID).Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("is_simulation = ? AND symbol = ?", isSim, symbol).
			Where("order_type <> ? AND cancel_remain_amount IS NULL", constant.OrderTypeLiquidation).
			Where("status IN ?", []string{constant.OrderStatusNew, constant.OrderStatusPartial}).
			Order("id").Pluck("order_id", &ids).Error
		if err != nil {
			return err
		}
		if !isSim && len(ids) > 0 {
			var legacy int64
			if err := tx.Model(&entity.Order{}).Where("order_id IN ? AND fee_rate IS NULL", ids).Count(&legacy).Error; err != nil {
				return err
			}
			if legacy > 0 {
				return ErrLegacyReserve
			}
		}
		for _, id := range ids {
			if err := enqueue(tx, id, constant.TopicCancelOrder); err != nil {
				return err
			}
		}
		return nil
	})
	return ids, err
}
