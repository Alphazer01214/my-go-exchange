package account

import (
	"context"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func lockMember(tx *gorm.DB, id int64) error {
	if id <= 0 {
		return constant.ErrAccountNotFound
	}
	return tx.Select("id").Clauses(clause.Locking{Strength: "UPDATE"}).First(&entity.Member{}, id).Error
}

func (s *Service) OpenAccount(ctx context.Context, id int64, req OpenAccountReq) (*AccountStatus, error) {
	if !req.Accepted || req.AgreementVersion != constant.AccountAgreementVersion {
		return nil, constant.ErrAgreementRequired
	}
	return s.open(ctx, id, req.AgreementVersion, constant.AccountTypeFunding, constant.AccountTypeSpot)
}

func (s *Service) OpenContract(ctx context.Context, id int64, req OpenAccountReq) (*AccountStatus, error) {
	if !req.Accepted || req.AgreementVersion != constant.ContractAgreementVersion {
		return nil, constant.ErrAgreementRequired
	}
	return s.open(ctx, id, req.AgreementVersion, constant.AccountTypeContract)
}

func (s *Service) open(ctx context.Context, id int64, version string, kinds ...string) (*AccountStatus, error) {
	var status *AccountStatus
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockMember(tx, id); err != nil {
			return err
		}
		if len(kinds) == 1 && kinds[0] == constant.AccountTypeContract {
			if err := requireOpened(tx, id, constant.AccountTypeFunding, constant.AccountTypeSpot); err != nil {
				return err
			}
		}
		if err := provision(tx, id, &version, kinds...); err != nil {
			return err
		}
		var err error
		status, err = readStatus(tx, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return status, nil
}

// The caller locks the member. An existing record retains its original
// consent, timestamps and status, even when new currencies are added.
func provision(tx *gorm.DB, id int64, version *string, kinds ...string) error {
	now := time.Now().UnixMilli()
	var assets []string
	if err := tx.Model(&entity.Asset{}).Where("enabled").Order("symbol").Pluck("symbol", &assets).Error; err != nil {
		return err
	}
	for _, kind := range kinds {
		opening := entity.AccountOpening{MemberID: id, AccountType: kind, Status: constant.AccountOpened, AgreementVersion: version, OpenedAt: now, UpdatedAt: now}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&opening).Error; err != nil {
			return err
		}
	}
	if err := requireOpened(tx, id, kinds...); err != nil {
		return err
	}
	var rows []entity.Account
	for _, kind := range kinds {
		count := len(rows)
		for _, asset := range assets {
			if kind == constant.AccountTypeContract && asset != constant.ContractAsset {
				continue
			}
			rows = append(rows, entity.Account{MemberID: id, Type: kind, Asset: asset, Enable: true, CreatedAt: now, UpdatedAt: now})
		}
		if len(rows) == count {
			return constant.ErrAssetNotFound
		}
	}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error
}

func requireOpened(tx *gorm.DB, id int64, kinds ...string) error {
	var rows []entity.AccountOpening
	if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("member_id=? AND account_type IN ?", id, kinds).Order("account_type").Find(&rows).Error; err != nil {
		return err
	}
	if len(rows) != len(kinds) {
		return constant.ErrAccountNotOpened
	}
	for _, r := range rows {
		if r.Status != constant.AccountOpened {
			return constant.ErrAccountDisabled
		}
	}
	return nil
}

func (s *Service) AccountStatus(ctx context.Context, id int64) (*AccountStatus, error) {
	db := s.db.WithContext(ctx)
	if id <= 0 {
		return nil, constant.ErrAccountNotFound
	}
	if err := db.Select("id").First(&entity.Member{}, id).Error; err != nil {
		return nil, err
	}
	return readStatus(db, id)
}

func readStatus(db *gorm.DB, id int64) (*AccountStatus, error) {
	var status AccountStatus
	if err := db.Where("member_id=?", id).Order("account_type").Find(&status.Openings).Error; err != nil {
		return nil, err
	}
	for _, row := range status.Openings {
		if row.Status != constant.AccountOpened {
			continue
		}
		switch row.AccountType {
		case constant.AccountTypeSpot:
			status.SpotOpened = true
		case constant.AccountTypeFunding:
			status.FundingOpened = true
		case constant.AccountTypeContract:
			status.ContractOpened = true
		}
	}
	var count int64
	if err := db.Model(&entity.Account{}).Where("member_id=? AND is_simulation AND type=? AND enable", id, constant.AccountTypeSpot).Count(&count).Error; err != nil {
		return nil, err
	}
	status.SimulationOpened = count > 0
	return &status, nil
}
