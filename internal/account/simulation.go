package account

import (
	"errors"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// InitializeSimulation grants the configured balance once, including when a
// previously created receiving account already exists or has been spent down.
func (s *Service) InitializeSimulation(id int64) (*entity.Account, error) {
	amount, err := decimal.NewFromString(s.cfg.Simulation.InitialUSDT)
	if err != nil || !amount.IsPositive() || !amount.Equal(amount.Truncate(constant.DecimalScale)) {
		return nil, errors.New("invalid simulation grant")
	}
	var acc entity.Account
	err = s.db.Transaction(func(tx *gorm.DB) error {
		var member entity.Member
		if err := tx.Select("id").Clauses(clause.Locking{Strength: "UPDATE"}).First(&member, id).Error; err != nil {
			return err
		}
		now := time.Now().UnixMilli()
		initial := entity.Account{MemberID: id, Type: constant.InstrumentTypeSpot, Asset: constant.SimulationAsset, IsSimulation: true, Enable: true, CreatedAt: now, UpdatedAt: now}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&initial).Error; err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("member_id=? AND type=? AND asset=? AND is_simulation=?", id, initial.Type, initial.Asset, true).First(&acc).Error; err != nil {
			return err
		}
		entry := entity.Transaction{AccountID: acc.ID, MemberID: id, Asset: acc.Asset, TxType: constant.TxTypeSimulationInit, Amount: amount, Balance: acc.Balance.Add(amount), Status: constant.TxStatusCompleted, CreatedAt: now}
		res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&entry)
		if res.Error != nil || res.RowsAffected == 0 {
			return res.Error
		}
		acc.Balance = entry.Balance
		acc.Available = acc.Available.Add(amount)
		acc.UpdatedAt = now
		return tx.Model(&acc).Select("balance", "available", "updated_at").Updates(&acc).Error
	})
	return &acc, err
}
