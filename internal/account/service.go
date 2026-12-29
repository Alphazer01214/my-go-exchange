package account

import (
	"fmt"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/mq"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

var ErrSimulationWithdrawForbidden = fmt.Errorf("simulated account cannot withdraw")

type Service struct {
	db  *gorm.DB
	cfg *config.Config
	bus *mq.Bus
}

func NewService(db *gorm.DB, cfg *config.Config, bus *mq.Bus) *Service {
	return &Service{
		db:  db,
		cfg: cfg,
		bus: bus,
	}
}

func (s *Service) CreateAccount(memberID int64, asset string, isSim bool) (*entity.Account, error) {
	var total int64
	if err := s.db.Model(&entity.Asset{}).Where("symbol = ?", asset).Count(&total).Error; err != nil {
		return nil, err
	}
	if total == 0 {
		return nil, constant.ErrAssetNotFound
	}
	account := &entity.Account{
		MemberID:     memberID,
		Type:         constant.InstrumentTypeSpot,
		Asset:        asset,
		IsSimulation: isSim,
		Balance:      decimal.Zero,
		Available:    decimal.Zero,
		Frozen:       decimal.Zero,
		Enable:       true,
	}
	if err := s.db.Create(account).Error; err != nil {
		return nil, err
	}
	return account, nil
}

func (s *Service) Deposit(memberID int64, req DepositReq) error {
	amount, err := decimal.NewFromString(req.Amount)
	if err != nil {
		return err
	}
	if amount.LessThanOrEqual(decimal.Zero) {
		return constant.ErrInvalidNumber
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		acc, err := IncreaseBalance(tx, memberID, req.Asset, req.IsSim, amount)
		if err != nil {
			return err
		}
		return Record(tx, acc, constant.TxTypeDeposit, amount, decimal.Zero, acc.Balance, constant.TxStatusSuccess)
	})
}

func (s *Service) Withdraw(memberID int64, req WithdrawReq) error {
	if req.IsSim {
		return ErrSimulationWithdrawForbidden
	}
	amount, err := decimal.NewFromString(req.Amount)
	if err != nil {
		return err
	}
	if amount.LessThanOrEqual(decimal.Zero) {
		return constant.ErrInvalidNumber
	}

	return s.db.Transaction(func(tx *gorm.DB) error {
		acc, err := DecreaseBalance(tx, memberID, req.Asset, req.IsSim, amount)
		if err != nil {
			return err
		}
		return Record(tx, acc, constant.TxTypeWithdraw, amount, decimal.Zero, acc.Balance, constant.TxStatusSuccess)
	})
}

// Chain operations
// Deposit needs blockchain, impl later
func (s *Service) DepositChain(memberID int64, asset string, amountStr string, txid string) error {

	return nil
}

func (s *Service) WithdrawChain(memberID int64, req WithdrawReq) error {
	if req.IsSim {
		return ErrSimulationWithdrawForbidden
	}
	amount, err := decimal.NewFromString(req.Amount)
	if err != nil {
		return err
	}
	if amount.LessThanOrEqual(decimal.Zero) {
		return constant.ErrInvalidNumber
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
		Asset:    req.Asset,
		Amount:   amount,
		Fee:      fee,
		Status:   constant.WithdrawStatusPending,
		// IsSim:    req.IsSim,
	}
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		acc, err := Freeze(tx, memberID, req.Asset, req.IsSim, amount.Add(fee))
		if err != nil {
			return err
		}
		withdrawal.AccountID = acc.ID
		return tx.Create(withdrawal).Error
	}); err != nil {
		return err
	}

	txid, err := s.withdrawBlockchain(memberID, req.Asset, amount, fee, "req.Address", withdrawal.ID)
	if err != nil {
		return s.db.Transaction(func(tx *gorm.DB) error {
			if _, err := Unfreeze(tx, memberID, req.Asset, req.IsSim, amount.Add(fee)); err != nil {
				return err
			}
			return tx.Model(&withdrawal).Updates(map[string]interface{}{
				"status": constant.WithdrawStatusFailed,
			}).Error
		})
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		acc, err := DecreaseFrozen(tx, memberID, req.Asset, req.IsSim, amount.Add(fee))
		if err != nil {
			return err
		}
		if err := Record(tx, acc, constant.TxTypeWithdraw, amount, fee, acc.Balance, constant.TxStatusSuccess); err != nil {
			return err
		}
		return tx.Model(&withdrawal).Updates(map[string]interface{}{
			"status": constant.WithdrawStatusCompleted,
			"txid":   txid,
		}).Error
	})

}

// withdrawBlockchain returns txid, error
func (s *Service) withdrawBlockchain(memberID int64, symbol string, amount decimal.Decimal, fee decimal.Decimal, address string, id int64) (string, error) {

	return "", nil
}

// func (s *Service) finishWithdraw()
