package account

import (
	"context"
	"fmt"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/position"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func validTransferRoute(from, to, asset string) bool {
	if from == to || asset == "" || len(asset) > constant.MaxFundAssetBytes {
		return false
	}
	for _, kind := range []string{from, to} {
		switch kind {
		case constant.AccountTypeSpot, constant.AccountTypeFunding:
		case constant.AccountTypeContract:
			if asset != constant.ContractAsset {
				return false
			}
		default:
			return false
		}
	}
	return true
}

type transferPair struct {
	from, to    *entity.Account
	step, limit decimal.Decimal
}

// Match risk-cycle lock order: instruments, accounts by ID, then positions.
// The contract account lock serializes position creation with settlement.
func (s *Service) lockTransfer(tx *gorm.DB, id int64, from, to, asset string) (*transferPair, error) {
	if err := requireOpened(tx, id, from, to); err != nil {
		return nil, err
	}
	step, err := lockAssetStep(tx, asset)
	if err != nil {
		return nil, err
	}
	rules := map[string]*entity.Instrument{}
	if from == constant.AccountTypeContract {
		var instruments []entity.Instrument
		if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("type=? AND settle_asset=?", constant.InstrumentTypePerpetual, asset).Order("symbol").Find(&instruments).Error; err != nil {
			return nil, err
		}
		for i := range instruments {
			inst := &instruments[i]
			if s.cfg.Perpetual(inst.Symbol) {
				rules[inst.Symbol] = inst
			}
		}
	}
	var rows []entity.Account
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("member_id=? AND asset=? AND NOT is_simulation AND type IN ?", id, asset, []string{from, to}).Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) != 2 {
		return nil, constant.ErrAccountNotFound
	}
	src, dst := &rows[0], &rows[1]
	if src.Type != from {
		src, dst = dst, src
	}
	if !src.Enable || !dst.Enable {
		return nil, constant.ErrAccountDisabled
	}
	limit := src.Available
	if from == constant.AccountTypeContract {
		var positions []entity.Position
		if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("account_id=? AND amount<>0", src.ID).Order("id").Find(&positions).Error; err != nil {
			return nil, err
		}
		limit, err = position.Transferable(src, positions, rules, time.Now().UnixMilli())
		if err != nil {
			return nil, err
		}
	}
	return &transferPair{from: src, to: dst, step: step, limit: limit.Sub(limit.Mod(step))}, nil
}

func (s *Service) TransferAvailable(ctx context.Context, id int64, from, to, asset string) (decimal.Decimal, error) {
	if id <= 0 || !validTransferRoute(from, to, asset) {
		return decimal.Zero, constant.ErrInvalidTransfer
	}
	var limit decimal.Decimal
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		pair, err := s.lockTransfer(tx, id, from, to, asset)
		if err != nil {
			return err
		}
		limit = pair.limit
		return nil
	})
	return limit, err
}

func (s *Service) Transfer(ctx context.Context, id int64, req TransferReq) (*entity.Transfer, error) {
	if id <= 0 || req.IsSim || !validTransferRoute(req.FromType, req.ToType, req.Asset) || !fundClientID.MatchString(req.ClientID) || !fundAmount.MatchString(req.Amount) {
		return nil, constant.ErrInvalidTransfer
	}
	amount, err := decimal.NewFromString(req.Amount)
	if err != nil || !amount.IsPositive() {
		return nil, constant.ErrInvalidNumber
	}
	var receipt entity.Transfer
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockMember(tx, id); err != nil {
			return err
		}
		result := tx.Where("member_id=? AND client_id=?", id, req.ClientID).Limit(1).Find(&receipt)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 1 {
			if receipt.FromType != req.FromType || receipt.ToType != req.ToType || receipt.Asset != req.Asset || !receipt.Amount.Equal(amount) {
				return constant.ErrTransferConflict
			}
			return nil
		}
		pair, err := s.lockTransfer(tx, id, req.FromType, req.ToType, req.Asset)
		if err != nil {
			return err
		}
		if !amount.Mod(pair.step).IsZero() {
			return constant.ErrInvalidNumber
		}
		if amount.GreaterThan(pair.limit) {
			return constant.ErrTransferLimit
		}
		now := time.Now().UnixMilli()
		src, dst := pair.from, pair.to
		receipt = entity.Transfer{MemberID: id, ClientID: req.ClientID, Asset: req.Asset, Amount: amount,
			FromAccountID: src.ID, ToAccountID: dst.ID, FromType: src.Type, ToType: dst.Type,
			FromAvailable: src.Available.Sub(amount), ToAvailable: dst.Available.Add(amount),
			Status: constant.TxStatusCompleted, CreatedAt: now}
		if err := tx.Create(&receipt).Error; err != nil {
			return err
		}
		reference := fmt.Sprintf(constant.TransferReferenceFormat, receipt.ID)
		if err := postTransfer(tx, src, amount.Neg(), constant.TxTypeTransferOut, reference, now); err != nil {
			return err
		}
		return postTransfer(tx, dst, amount, constant.TxTypeTransferIn, reference, now)
	})
	if err != nil {
		return nil, err
	}
	return &receipt, nil
}

func postTransfer(tx *gorm.DB, a *entity.Account, delta decimal.Decimal, kind, reference string, now int64) error {
	a.Available = a.Available.Add(delta)
	a.Balance = a.Balance.Add(delta)
	a.UpdatedAt = now
	if err := tx.Model(a).Select("balance", "available", "updated_at").UpdateColumns(a).Error; err != nil {
		return err
	}
	return tx.Create(&entity.Transaction{MemberID: a.MemberID, AccountID: a.ID, Asset: a.Asset, TxType: kind,
		Amount: delta, Balance: a.Balance, Message: reference, Status: constant.TxStatusCompleted, CreatedAt: now}).Error
}

func (s *Service) ListTransfers(ctx context.Context, id int64, asset string, page, size int) ([]entity.Transfer, int64, error) {
	if id <= 0 || page < 1 || page > constant.MaxPage || size < 1 || size > constant.MaxPageSize {
		return nil, 0, constant.ErrInvalidTransfer
	}
	q := s.db.WithContext(ctx).Model(&entity.Transfer{}).Where("member_id=?", id)
	if asset != "" {
		q = q.Where("asset=?", asset)
	}
	var count int64
	if err := q.Count(&count).Error; err != nil {
		return nil, 0, err
	}
	var rows []entity.Transfer
	err := q.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error
	return rows, count, err
}
