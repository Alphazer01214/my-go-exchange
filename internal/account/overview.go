package account

import (
	"context"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type AssetRule struct {
	Symbol   string          `json:"symbol"`
	Name     string          `json:"name"`
	Step     decimal.Decimal `json:"step"`
	Contract bool            `json:"contract"`
}

func (s *Service) Assets(ctx context.Context) ([]AssetRule, error) {
	var rows []AssetRule
	err := s.db.WithContext(ctx).Model(&entity.Asset{}).Select("symbol,name,step").Where("enabled AND step>0").Order("symbol").Find(&rows).Error
	for i := range rows {
		rows[i].Contract = rows[i].Symbol == constant.ContractAsset
	}
	return rows, err
}

type Overview struct {
	Accounts   []entity.Account           `json:"accounts"`
	NetByAsset map[string]decimal.Decimal `json:"net_by_asset"`
}

// Ledger amounts only. No simulated assets, conversion or unrealized gains.
func (s *Service) Overview(ctx context.Context, id int64) (Overview, error) {
	data := Overview{NetByAsset: map[string]decimal.Decimal{}}
	err := s.db.WithContext(ctx).Where("member_id=? AND NOT is_simulation", id).Order("type,asset").Find(&data.Accounts).Error
	for _, a := range data.Accounts {
		data.NetByAsset[a.Asset] = data.NetByAsset[a.Asset].Add(a.Balance).Sub(a.Deficit)
	}
	return data, err
}

func (s *Service) FundDetail(ctx context.Context, memberID, id int64, kind string) (entity.FundRequest, error) {
	var row entity.FundRequest
	err := s.db.WithContext(ctx).Where("member_id=? AND kind=?", memberID, kind).First(&row, id).Error
	return row, err
}

func (s *Service) CancelWithdrawal(ctx context.Context, memberID, id int64) (*entity.FundRequest, error) {
	var r entity.FundRequest
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("member_id=? AND kind=?", memberID, constant.TxTypeWithdraw).First(&r, id).Error; err != nil {
			return err
		}
		if r.Status == constant.FundStatusCancelled {
			return nil
		}
		if r.Status != constant.FundStatusPending {
			return constant.ErrFundReviewed
		}
		now := time.Now().UnixMilli()
		if err := releaseWithdrawal(tx, &r, now); err != nil {
			return err
		}
		r.Status = constant.FundStatusCancelled
		r.ReviewedAt = &now
		return tx.Model(&r).Select("status", "reviewed_at").Updates(&r).Error
	})
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func releaseWithdrawal(tx *gorm.DB, r *entity.FundRequest, now int64) error {
	a, err := lockFunding(tx, r.MemberID, r.Asset)
	if err != nil {
		return err
	}
	if a.ID != r.AccountID || a.Frozen.LessThan(r.Amount) {
		return constant.ErrAccountInvalidFrozenAmount
	}
	a.Frozen = a.Frozen.Sub(r.Amount)
	a.Available = a.Available.Add(r.Amount)
	return saveFunding(tx, a, now)
}
