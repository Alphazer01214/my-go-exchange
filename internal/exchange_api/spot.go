package exchange_api

import (
	"time"

	"my-go-exchange/internal/account"
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/spot"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Service) Spot(memberID int64, req PlaceSpotOrderReq) (*entity.Order, error) {
	price, amount, err := parseLimit(memberID, req.ClientID, req.OrderType, req.OrderSide, req.Price, req.Amount)
	if err != nil {
		return nil, err
	}

	var order entity.Order
	err = s.db.Transaction(func(tx *gorm.DB) error {
		prior, err := lockClientOrder(tx, memberID, req.ClientID, req.IsSim)
		if err != nil {
			return err
		}
		if prior != nil {
			order = *prior
			original := order.BaseAmount
			if order.OrderSide == constant.OrderSideBuy {
				original = order.QuoteAmount
			}
			if order.InstrumentType != constant.InstrumentTypeSpot || order.Symbol != req.Symbol ||
				order.OrderSide != req.OrderSide || order.OrderType != req.OrderType ||
				!price.Equal(order.Price) || !amount.Equal(original) {
				return ErrClientConflict
			}
			return nil
		}

		if !s.cfg.SupportsSpot(req.Symbol, req.IsSim) {
			return ErrInvalidRequest
		}
		var inst entity.Instrument
		found := tx.Clauses(clause.Locking{Strength: "SHARE"}).
			Where("symbol = ? AND type = ?", req.Symbol, constant.InstrumentTypeSpot).
			Where("enable AND enable_exchange").Limit(1).Find(&inst)
		if found.Error != nil {
			return found.Error
		}
		if found.RowsAffected == 0 || inst.BaseAsset == "" || inst.QuoteAsset == "" || inst.BaseAsset == inst.QuoteAsset ||
			!inst.PriceTick.IsPositive() || !inst.AmountStep.IsPositive() || !price.Mod(inst.PriceTick).IsZero() {
			return ErrInvalidRequest
		}

		if err := checkAssets(tx, inst.BaseAsset, inst.QuoteAsset); err != nil {
			return err
		}

		buy := req.OrderSide == constant.OrderSideBuy
		base, quote := amount, price.Mul(amount).Round(constant.DecimalScale)
		rate := inst.SellFeeRate
		if buy {
			base, _ = amount.QuoRem(price, constant.DecimalScale)
			base = base.Sub(base.Mod(inst.AmountStep))
			quote = amount
			rate = inst.BuyFeeRate
		}
		if !base.IsPositive() || !validNumber(base.String()) || !base.Mod(inst.AmountStep).IsZero() || base.LessThan(inst.MinVolume) ||
			(inst.MaxVolume.IsPositive() && base.GreaterThan(inst.MaxVolume)) ||
			!price.Mul(base).Round(constant.DecimalScale).IsPositive() || !validNumber(quote.String()) ||
			rate.IsNegative() || rate.GreaterThan(decimal.NewFromInt(1)) {
			return ErrInvalidRequest
		}
		// 最小价格刻度与数量步长的乘积必须能精确入账，防止分笔成交超出冻结额。
		tickLot := inst.PriceTick.Mul(inst.AmountStep)
		if !req.IsSim && !tickLot.Equal(tickLot.Truncate(constant.DecimalScale)) {
			return ErrInvalidRequest
		}
		now := time.Now().UnixMilli()
		order = entity.Order{
			OrderID:        uuid.NewString(),
			MemberID:       memberID,
			ClientID:       req.ClientID,
			Symbol:         inst.Symbol,
			InstrumentType: inst.Type,
			OrderType:      req.OrderType,
			OrderSide:      req.OrderSide,
			Price:          price,
			BaseAmount:     base,
			QuoteAmount:    quote,
			RemainAmount:   base,
			IsSimulation:   req.IsSim,
			Status:         constant.OrderStatusNew,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		if err := reserveSpot(tx, &order, &inst, rate); err != nil {
			return err
		}
		return createOrder(tx, &order)
	})
	if err != nil {
		return nil, err
	}
	return &order, nil
}

func reserveSpot(tx *gorm.DB, order *entity.Order, inst *entity.Instrument, rate decimal.Decimal) error {
	buy := order.OrderSide == constant.OrderSideBuy
	spend, receive := inst.BaseAsset, inst.QuoteAsset
	if buy {
		spend, receive = receive, spend
	}
	reserve := order.BaseAmount
	if order.IsSimulation {
		order.SimulationFeeRate = rate
		if buy {
			reserve = order.QuoteAmount.Add(spot.Fee(order.QuoteAmount, rate))
		}
	} else {
		order.FeeRate = &rate
		var err error
		reserve, err = spot.Reserve(order)
		if err != nil {
			return ErrInvalidRequest
		}
	}
	if !validNumber(reserve.String()) {
		return ErrInvalidRequest
	}
	// 缺失的收款账户在结算时创建，已停用账户不能重新创建。
	var disabled int64
	if err := tx.Model(&entity.Account{}).
		Where("member_id = ? AND type = ? AND asset = ?", order.MemberID, order.InstrumentType, receive).
		Where("is_simulation = ? AND NOT enable", order.IsSimulation).Count(&disabled).Error; err != nil {
		return err
	}
	if disabled > 0 {
		return ErrInvalidRequest
	}
	funds := tx.Where("type = ?", constant.InstrumentTypeSpot).Session(&gorm.Session{})
	acc, err := account.Freeze(funds, order.MemberID, spend, order.IsSimulation, reserve)
	if err != nil {
		return err
	}
	if !acc.Enable {
		return ErrInvalidRequest
	}
	order.AccountID = acc.ID
	return nil
}
