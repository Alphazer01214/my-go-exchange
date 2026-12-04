package account

import (
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/mq"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type Service struct {
	db *gorm.DB
	cfg *config.Config
	bus *mq.Bus
}

func NewService(db *gorm.DB, cfg *config.Config, bus *mq.Bus) *Service {
	return &Service{
		db: db,
		cfg: cfg,
		bus: bus,
	}
}

// Getters

func (s *Service) GetAccounts(memberID int64) ([]entity.Account, int64, error) {
	var accounts []entity.Account
	var total int64
	q := s.db.Where("member_id = ?").Find(&accounts).Count(&total).Order("asset desc")
	if q.Error != nil {
		return nil, 0, q.Error
	}
	return accounts, total, nil
}

func (s *Service) GetAccount(memberID int64, asset string) (*entity.Account, error) {
	var account entity.Account
	q := s.db.Where("member_id = ? AND asset = ?", memberID, asset).First(&account)
	if q.Error != nil {
		return nil, q.Error
	}
	return &account, nil
}

func (s *Service) GetTransactions(memberID int64, symbol string, page int, size int) ([]entity.Transaction, int64, error) {
	var txs []entity.Transaction
	var total int64
	q := s.db.Model(&entity.Transaction{}).Where("member_id = ?", memberID)
	if symbol != "" {
		q = q.Where("asset = ?")
	}
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := q.Order("time desc").Offset((page - 1) * size).Limit(size).Find(&txs).Error; err != nil {
		return nil, 0, err
	}
	return txs, total, nil

}

func (s *Service) GetWithdrawals(memberID int64, symbol string, page int, size int) ([]entity.Withdrawal, int64, error) {
	var withdrawals []entity.Withdrawal
	var total int64
	q := s.db.Model(&entity.Withdrawal{}).Where("member_id = ?", memberID)
	if symbol != "" {
		q = q.Where("asset = ?")
	}
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := q.Order("created_at desc").Offset((page - 1) * size).Limit(size).Find(&withdrawals).Error; err != nil {
		return nil, 0, err
	}
	return withdrawals, total, nil
}

// Fund operations

// Deposit needs blockchain, impl later
func (s *Service) Deposit(memberID int64, asset string, amountStr string, txid string) error {

	return nil
}

func (s *Service) Withdraw(memberID int64, req WithdrawReq) error {
	amount, err := decimal.NewFromString(req.Amount)
	if err != nil {
		return err
	}
	if amount.LessThanOrEqual(decimal.Zero) {
		return constant.ErrInvalidNumber
	}
	if req.Address == "" {
		return constant.ErrInvalidAddress
	}

	var asset entity.Asset
	if err := s.db.Model(&asset).Where("symbol = ?", req.Asset).First(&asset).Error; err != nil {
		return err
	}
	if asset.EnableWithdraw == false {
		return constant.ErrAssetNotWithdrawable
	}
	fee := amount.Mul(asset.WithdrawFeeRate)
	arrived := amount.Sub(fee)
	if arrived.LessThanOrEqual(decimal.Zero) {
		return constant.ErrInvalidNumber
	}
	withdrawal := &entity.Withdrawal{
		MemberID: memberID,
		Asset: req.Asset,
		Amount: amount,
		Fee: fee,
		Address: req.Address,
		Status: constant.WithdrawStatusPending,
	}
	if err := s.db.Transaction(func(tx *gorm.DB)error {
		if _, err := Freeze(tx, memberID, req.Asset, amount.Add(fee)); err != nil {
			return err
		}
		return tx.Create(withdrawal).Error
	}); err != nil {
		return err
	}

	txid, err := s.withdrawBlockchain(memberID, req.Asset, amount, fee, req.Address, withdrawal.ID)
	if err != nil {
		return s.db.Transaction(func(tx *gorm.DB) error {
			if _, err := Unfreeze(tx, memberID, req.Asset, amount.Add(fee)); err != nil {
				return err
			} 
			return tx.Model(&withdrawal).Updates(map[string]interface{}{
"status": constant.WithdrawStatusFailed,
			}).Error
		})
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		acc, err := DecreaseFrozen(tx, memberID, req.Asset, amount.Add(fee))
		if err != nil {
			return err
		}
		if err := Record(tx, memberID, req.Asset, constant.TxTypeWithdraw, amount, fee, acc.Balance, "success"); err != nil {
			return err
		}
		return tx.Model(&withdrawal).Updates(map[string]interface{}{
			"status": constant.WithdrawStatusCompleted,
			"txid": txid,
		}).Error
	})
	
}

// withdrawBlockchain returns txid, error
func (s *Service) withdrawBlockchain(memberID int64, symbol string, amount decimal.Decimal, fee decimal.Decimal, address string, id int64) (string, error) {

	return "", nil
}

// func (s *Service) finishWithdraw()