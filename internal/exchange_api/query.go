package exchange_api

import (
	"context"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/position"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func memberOrders(db *gorm.DB, memberID int64) *gorm.DB {
	return db.Model(&entity.Order{}).
		Where("member_id = ?", memberID).
		Where("instrument_type IN ?", []string{constant.InstrumentTypeSpot, constant.InstrumentTypePerpetual})
}

func (s *Service) orders(ctx context.Context, memberID int64, isSim bool, symbol string) *gorm.DB {
	q := memberOrders(s.db.WithContext(ctx), memberID).Where("is_simulation = ?", isSim)
	if symbol != "" {
		q = q.Where("symbol = ?", symbol)
	}
	return q
}

func (s *Service) GetOrder(ctx context.Context, memberID int64, orderID string, isSim bool) (*entity.Order, error) {
	var order entity.Order
	err := s.orders(ctx, memberID, isSim, "").Where("order_id = ?", orderID).First(&order).Error
	return &order, err
}

func (s *Service) ListOpen(ctx context.Context, memberID int64, symbol string, isSim bool) ([]entity.Order, error) {
	var orders []entity.Order
	err := s.orders(ctx, memberID, isSim, symbol).
		Where("status IN ?", []string{constant.OrderStatusNew, constant.OrderStatusPartial}).
		Order("created_at DESC, id DESC").Find(&orders).Error
	return orders, err
}

func (s *Service) ListCancelled(ctx context.Context, memberID int64, symbol string, isSim bool) ([]entity.Order, error) {
	var orders []entity.Order
	err := s.orders(ctx, memberID, isSim, symbol).
		Where("status = ?", constant.OrderStatusCancelled).
		Order("created_at DESC, id DESC").Find(&orders).Error
	return orders, err
}

func (s *Service) ListHistory(ctx context.Context, memberID int64, symbol string, isSim bool, page, size int) ([]entity.Order, int64, error) {
	var orders []entity.Order
	var total int64
	q := s.orders(ctx, memberID, isSim, symbol)
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := q.Order("created_at DESC, id DESC").Offset((page - 1) * size).Limit(size).Find(&orders).Error
	return orders, total, err
}

func (s *Service) ListTrades(ctx context.Context, memberID int64, symbol, orderID string, isSim bool, page, size int) ([]entity.TradeDetail, int64, error) {
	own := s.orders(ctx, memberID, isSim, symbol)
	if orderID != "" {
		if _, err := s.GetOrder(ctx, memberID, orderID, isSim); err != nil {
			return nil, 0, err
		}
		own = own.Where("order_id = ?", orderID)
	}
	var trades []entity.TradeDetail
	var total int64
	q := s.db.WithContext(ctx).Model(&entity.TradeDetail{}).Where("order_id IN (?)", own.Select("order_id"))
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := q.Order("timestamp DESC, trade_id DESC").Offset((page - 1) * size).Limit(size).Find(&trades).Error
	return trades, total, err
}

func (s *Service) ListPositions(ctx context.Context, memberID int64, symbol string) ([]entity.Position, error) {
	db := s.db.WithContext(ctx)
	accounts := db.Model(&entity.Account{}).Select("id").
		Where("member_id = ? AND type = ? AND NOT is_simulation", memberID, constant.AccountTypeContract)
	query := db.Where("account_id IN (?)", accounts)
	if symbol != "" {
		query = query.Where("symbol = ?", symbol)
	}
	var positions []entity.Position
	err := query.Order("symbol, position_side").Find(&positions).Error
	return positions, err
}

func (s *Service) GetRisk(ctx context.Context, memberID int64, asset string) (position.Risk, error) {
	var snapshot position.Risk
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rules []entity.Instrument
		if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).
			Where("type = ? AND settle_asset = ?", constant.InstrumentTypePerpetual, asset).
			Order("symbol").Find(&rules).Error; err != nil {
			return err
		}
		insts := map[string]*entity.Instrument{}
		for i := range rules {
			insts[rules[i].Symbol] = &rules[i]
		}
		var account entity.Account
		if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).
			Where("member_id = ? AND asset = ? AND type = ? AND NOT is_simulation", memberID, asset, constant.AccountTypeContract).
			First(&account).Error; err != nil {
			return err
		}
		var positions []entity.Position
		if err := tx.Where("account_id = ? AND amount <> 0", account.ID).Find(&positions).Error; err != nil {
			return err
		}
		for i := range positions {
			p := &positions[i]
			if !s.cfg.Perpetual(p.Symbol) || !position.Fresh(insts[p.Symbol], time.Now().UnixMilli()) {
				return ErrMarkUnavailable
			}
		}
		snapshot = position.Assess(&account, positions, insts)
		if !account.Enable {
			snapshot.Free = decimal.Zero
		}
		return nil
	})
	return snapshot, err
}
