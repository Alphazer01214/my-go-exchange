package position

import (
	"errors"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func LockPosition(tx *gorm.DB, accountID int64, symbol string, side string) (*entity.Position, error) {
	var pos entity.Position
	if err := tx.Clauses(clause.Locking{
		Strength: "update",
	}).Where("account_id = ? and symbol = ? and position_side = ?", accountID, symbol, side).First(&pos).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &pos, nil
}

// Fill 将 order 的一笔成交 trade 记入仓位（开仓/加仓/减仓/平仓）并在事务内落库。
// 仓位方向取 order.PositionSide：long+buy / short+sell 为开仓加仓，long+sell / short+buy 为减仓平仓。
func Fill(tx *gorm.DB, order *entity.Order, trade *entity.TradeEvent) (*entity.Position, error) {
	if order.AccountID <= 0 {
		return nil, constant.ErrInvalidNumber
	}
	pos, err := LockPosition(tx, order.AccountID, order.Symbol, order.PositionSide)
	if err != nil {
		return nil, err
	}
	return FillLocked(tx, pos, order, trade)
}

func FillLocked(tx *gorm.DB, pos *entity.Position, order *entity.Order, trade *entity.TradeEvent) (*entity.Position, error) {
	if pos == nil {
		pos = &entity.Position{
			PositionID:   uuid.New().String(),
			AccountID:    order.AccountID,
			Symbol:       order.Symbol,
			PositionSide: order.PositionSide,
			MarginMode:   order.PositionMarginMode,
			Leverage:     order.Leverage,
		}
	}
	if err := applyFill(pos, order, trade); err != nil {
		return nil, err
	}
	pos.RealizedPnl = pos.RealizedPnl.Round(constant.DecimalScale)
	now := time.Now().UnixMilli()
	if pos.CreatedAt == 0 {
		pos.CreatedAt = now
	}
	pos.UpdatedAt = now
	if pos.ID == 0 {
		return pos, tx.Create(pos).Error
	}
	return pos, tx.Model(pos).Select("*").UpdateColumns(pos).Error
}

func applyFill(pos *entity.Position, order *entity.Order, trade *entity.TradeEvent) error {
	if !trade.Amount.IsPositive() {
		return constant.ErrInvalidNumber
	}
	// 同一仓位必须保持同一杠杆
	if pos.Amount.Abs().IsPositive() && pos.Leverage.IsPositive() && !pos.Leverage.Equal(order.Leverage) {
		return constant.ErrPositionInvalidLeverage
	}

	if !IsReduce(order) {
		if pos.Amount.IsZero() {
			pos.MarginMode = order.PositionMarginMode
			pos.Leverage = order.Leverage
		}
		if pos.MarginMode != order.PositionMarginMode {
			return constant.ErrPositionInvalidLeverage
		}
		// open/add，空仓持仓量记为负数
		margin, err := fillMargin(order, trade)
		if err != nil {
			return err
		}
		pos.EntryPrice = pos.EntryPrice.Mul(pos.Amount.Abs()).Add(trade.Price.Mul(trade.Amount)).DivRound(pos.Amount.Abs().Add(trade.Amount), constant.DecimalScale)
		if pos.PositionSide == constant.PositionSideShort {
			pos.Amount = pos.Amount.Sub(trade.Amount)
		} else {
			pos.Amount = pos.Amount.Add(trade.Amount)
		}
		pos.Margin = pos.Margin.Add(margin)
		pos.LiquidationPrice = CalculateLiquidationPrice(pos.EntryPrice, pos.Margin, pos.Amount)
		return nil
	}

	// reduce/close
	if pos.Amount.Abs().LessThan(trade.Amount) {
		return constant.ErrPositionInsufficientAmount
	}
	// 保证金按减仓比例释放，使用变动前的持仓绝对值
	pos.Margin = pos.Margin.Sub(pos.Margin.Mul(trade.Amount).DivRound(pos.Amount.Abs(), constant.DecimalScale))
	if pos.PositionSide == constant.PositionSideLong {
		pos.RealizedPnl = pos.RealizedPnl.Add(trade.Price.Sub(pos.EntryPrice).Mul(trade.Amount))
		pos.Amount = pos.Amount.Sub(trade.Amount)
	} else {
		pos.RealizedPnl = pos.RealizedPnl.Add(pos.EntryPrice.Sub(trade.Price).Mul(trade.Amount))
		pos.Amount = pos.Amount.Add(trade.Amount)
	}
	if pos.Amount.IsZero() {
		pos.Liquidating = false
		pos.EntryPrice = decimal.Zero
		pos.LiquidationPrice = decimal.Zero
		pos.Margin = decimal.Zero
	}
	return nil
}

func IsReduce(order *entity.Order) bool {
	if order.PositionSide == constant.PositionSideLong {
		return order.OrderSide == constant.OrderSideSell
	}
	return order.OrderSide == constant.OrderSideBuy
}

func fillMargin(order *entity.Order, trade *entity.TradeEvent) (decimal.Decimal, error) {
	if !order.Leverage.IsPositive() {
		return decimal.Zero, constant.ErrPositionInvalidLeverage
	}
	return MarginDelta(order, trade.Turnover), nil
}

func AddMargin(tx *gorm.DB, accountID int64, symbol string, side string, margin decimal.Decimal) (*entity.Position, error) {
	// Implementation for adding margin to a position
	pos, err := LockPosition(tx, accountID, symbol, side)
	if err != nil {
		return nil, err
	}
	if pos == nil {
		return nil, constant.ErrPositionNotFound
	}
	pos.Margin = pos.Margin.Add(margin)
	pos.UpdatedAt = time.Now().UnixMilli()
	pos.LiquidationPrice = CalculateLiquidationPrice(pos.EntryPrice, pos.Margin, pos.Amount)
	if err := tx.Model(pos).Updates(map[string]interface{}{
		"margin":            pos.Margin,
		"updated_at":        pos.UpdatedAt,
		"liquidation_price": pos.LiquidationPrice,
	}).Error; err != nil {
		return nil, err
	}
	return pos, nil
}

func CalculateLiquidationPrice(entryPrice, margin, amount decimal.Decimal) decimal.Decimal {
	// amount 带方向：多仓为正、空仓为负
	return entryPrice.Mul(decimal.NewFromInt(1).Sub(margin.Div(entryPrice.Mul(amount))))
}
