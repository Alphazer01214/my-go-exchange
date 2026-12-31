package account

import (
	"context"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"gorm.io/gorm"
)

func (s *Service) accounts(ctx context.Context, memberID int64, isSim bool, kind string) *gorm.DB {
	return s.db.WithContext(ctx).Model(&entity.Account{}).Where("member_id = ? AND is_simulation = ? AND type = ?", memberID, isSim, kind)
}

func (s *Service) ListAccounts(ctx context.Context, memberID int64, isSim bool, kind string) ([]entity.Account, int64, error) {
	var accounts []entity.Account
	var total int64
	q := s.accounts(ctx, memberID, isSim, kind)
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := q.Order("asset DESC").Find(&accounts).Error; err != nil {
		return nil, 0, err
	}
	return accounts, total, nil
}

func (s *Service) GetAccount(ctx context.Context, memberID int64, asset string, isSim bool, kind string) (*entity.Account, error) {
	var account entity.Account
	q := s.accounts(ctx, memberID, isSim, kind).Where("asset = ?", asset)
	if err := q.First(&account).Error; err != nil {
		return nil, err
	}
	return &account, nil
}

func (s *Service) ListTransactions(ctx context.Context, memberID int64, asset string, isSim bool, kind string, page, size int) ([]entity.Transaction, int64, error) {
	var txs []entity.Transaction
	var total int64
	accountIDs := s.accounts(ctx, memberID, isSim, kind).Select("id")
	q := s.db.WithContext(ctx).Model(&entity.Transaction{}).Where("member_id = ?", memberID).
		Where("account_id IN (?)", accountIDs)
	if asset != "" {
		q = q.Where("asset = ?", asset)
	}
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := q.Order("created_at DESC, id DESC").Offset((page - 1) * size).Limit(size).Find(&txs).Error; err != nil {
		return nil, 0, err
	}
	return txs, total, nil
}

// ListFundRequests limits the result to one member's manual funding history.
func (s *Service) ListFundRequests(ctx context.Context, memberID int64, kind, asset string, page, size int) ([]entity.FundRequest, int64, error) {
	if memberID <= 0 || (kind != constant.TxTypeDeposit && kind != constant.TxTypeWithdraw) || page < 1 || page > constant.MaxPage || size < 1 || size > constant.MaxPageSize {
		return nil, 0, constant.ErrInvalidFundRequest
	}
	q := s.db.WithContext(ctx).Model(&entity.FundRequest{}).Where("member_id=? AND kind=?", memberID, kind)
	if asset != "" {
		q = q.Where("asset=?", asset)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []entity.FundRequest
	err := q.Order("id DESC").Limit(size).Offset((page - 1) * size).Find(&rows).Error
	return rows, total, err
}
