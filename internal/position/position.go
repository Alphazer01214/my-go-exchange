package position

import (
	"errors"
	"my-go-exchange/internal/entity"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func LockPosition(tx *gorm.DB, accountID int64, symbol string, side string) (*entity.Position, error) {
	var positions *entity.Position
	if err := tx.Clauses(clause.Locking{
		Strength: "update",
	}).Where("account_id = ? and symbol = ? and position_side = ?", accountID, symbol, side).First(&positions).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return positions, nil
}

func Open(tx *gorm.DB, order *entity.Order, trade *entity.TradeEvent) (*entity.Position, error) {
	position, err := LockPosition(tx, order.AccountID, order.Symbol, order.PositionSide)
	if err != nil {
		return nil, err
	}
	if position == nil {
		// 开仓
		position = &entity.Position{
			AccountID:    order.AccountID,
			Symbol:       order.Symbol,
			PositionSide: order.PositionSide,
			Amount:       trade.Amount,
			EntryPrice:   trade.Price,
			Margin:       order.Margin,
			Leverage:     order.Leverage,
		}
	} else if position.PositionSide == order.PositionSide {
		// 加仓
		position.EntryPrice = position.EntryPrice.Mul(position.Amount).Add(trade.Price.Mul(trade.Amount)).Div(trade.Amount.Add(position.Amount))
		position.Amount = position.Amount.Add(trade.Amount)
		// position.Margin = position.Margin.Add(order.QuoteAmount.Div(order.Leverage))
	} else {
		// 平仓
		if position.Amount.LessThan(trade.Amount) {
			return nil, errors.New("insuffician amount")
		}
		position.Amount = position.Amount.Sub(trade.Amount)
		if position.Amount.IsZero() {
			position.EntryPrice = decimal.Zero
		}
	}
	return position, nil
}
