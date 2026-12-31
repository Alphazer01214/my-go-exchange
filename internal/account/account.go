package account

import (
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// LockAccount is used by spot order reservations and settlement only.
func LockAccount(tx *gorm.DB, memberID int64, symbol string, isSim bool) (*entity.Account, error) {
	var account entity.Account
	if err := tx.Clauses(clause.Locking{
		Strength: "update",
	}).Where("member_id = ? and asset = ? and is_simulation = ? and type = ?", memberID, symbol, isSim, constant.InstrumentTypeSpot).First(&account).Error; err != nil {
		return nil, err
	}
	return &account, nil
}

func LockAccountByAccountID(tx *gorm.DB, accountID int64) (*entity.Account, error) {
	var account entity.Account
	if err := tx.Clauses(clause.Locking{
		Strength: "update",
	}).Where("id = ?", accountID).First(&account).Error; err != nil {
		return nil, err
	}
	return &account, nil
}

func IncreaseBalance(tx *gorm.DB, memberID int64, symbol string, isSim bool, amount decimal.Decimal) (*entity.Account, error) {
	acc, err := LockAccount(tx, memberID, symbol, isSim)
	if err != nil {
		return nil, err
	}
	acc.Balance = acc.Balance.Add(amount)
	acc.Available = acc.Available.Add(amount)
	if err := tx.Model(acc).Updates(map[string]interface{}{
		"balance":   acc.Balance,
		"available": acc.Available,
	}).Error; err != nil {
		return nil, err
	}
	return acc, nil
}

func DecreaseBalance(tx *gorm.DB, memberID int64, symbol string, isSim bool, amount decimal.Decimal) (*entity.Account, error) {
	acc, err := LockAccount(tx, memberID, symbol, isSim)
	if err != nil {
		return nil, err
	}
	if acc.Available.LessThan(amount) {
		return nil, constant.ErrAccountInsufficientBalance
	}
	acc.Balance = acc.Balance.Sub(amount)
	acc.Available = acc.Available.Sub(amount)
	if err := tx.Model(acc).Updates(map[string]interface{}{
		"balance":   acc.Balance,
		"available": acc.Available,
	}).Error; err != nil {
		return nil, err
	}
	return acc, nil
}

func Freeze(tx *gorm.DB, memberID int64, symbol string, isSim bool, amount decimal.Decimal) (*entity.Account, error) {
	acc, err := LockAccount(tx, memberID, symbol, isSim)
	if err != nil {
		return nil, err
	}
	if acc.Available.LessThan(amount) {
		return nil, constant.ErrAccountInsufficientBalance
	}
	acc.Available = acc.Available.Sub(amount)
	acc.Frozen = acc.Frozen.Add(amount)
	acc.UpdatedAt = time.Now().UnixMilli()
	if err := tx.Model(acc).UpdateColumns(map[string]interface{}{
		"updated_at": acc.UpdatedAt,
		"available":  acc.Available,
		"frozen":     acc.Frozen,
	}).Error; err != nil {
		return nil, err
	}
	return acc, nil
}

func Unfreeze(tx *gorm.DB, memberID int64, symbol string, isSim bool, amount decimal.Decimal) (*entity.Account, error) {
	acc, err := LockAccount(tx, memberID, symbol, isSim)
	if err != nil {
		return nil, err
	}
	if acc.Frozen.LessThan(amount) {
		return nil, constant.ErrAccountInvalidFrozenAmount
	}
	acc.Available = acc.Available.Add(amount)
	acc.Frozen = acc.Frozen.Sub(amount)
	if err := tx.Model(acc).Updates(map[string]interface{}{
		"available": acc.Available,
		"frozen":    acc.Frozen,
	}).Error; err != nil {
		return nil, err
	}
	return acc, nil
}

func DecreaseFrozen(tx *gorm.DB, memberID int64, symbol string, isSim bool, amount decimal.Decimal) (*entity.Account, error) {
	acc, err := LockAccount(tx, memberID, symbol, isSim)
	if err != nil {
		return nil, err
	}
	if acc.Frozen.LessThan(amount) {
		return nil, constant.ErrAccountInvalidFrozenAmount
	}
	acc.Frozen = acc.Frozen.Sub(amount)
	acc.Balance = acc.Balance.Sub(amount)
	if err := tx.Model(acc).Updates(map[string]interface{}{
		"frozen":  acc.Frozen,
		"balance": acc.Balance,
	}).Error; err != nil {
		return nil, err
	}
	return acc, nil
}

func Record(tx *gorm.DB, acc *entity.Account, txType string,
	amount decimal.Decimal, fee decimal.Decimal, balance decimal.Decimal, message string) error {
	return tx.Create(&entity.Transaction{
		MemberID:  acc.MemberID,
		AccountID: acc.ID,
		Asset:     acc.Asset,
		TxType:    txType,
		Amount:    amount,
		Fee:       fee,
		Message:   message,
		Balance:   balance,
	}).Error
}
