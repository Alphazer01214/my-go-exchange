package account

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	fundAmount   = regexp.MustCompile(fmt.Sprintf(constant.OrderNumberPattern, constant.IntegerDigits, constant.DecimalScale))
	fundClientID = regexp.MustCompile(constant.FundClientIDPattern)
)

func (s *Service) Deposit(ctx context.Context, memberID int64, req DepositReq) (*entity.FundRequest, error) {
	if req.IsSim || (req.Channel != "" && req.Channel != constant.ManualChannel) {
		return nil, constant.ErrInvalidFundRequest
	}
	return s.submit(ctx, entity.FundRequest{MemberID: memberID, Kind: constant.TxTypeDeposit, Asset: req.Asset, ClientID: req.ClientID}, req.Amount)
}

func (s *Service) Withdraw(ctx context.Context, memberID int64, req WithdrawReq) (*entity.FundRequest, error) {
	address := strings.TrimSpace(req.Address)
	if req.IsSim || (req.Channel != "" && req.Channel != constant.ManualChannel) || address == "" || !utf8.ValidString(address) || utf8.RuneCountInString(address) > constant.MaxFundAddressRunes || strings.ContainsRune(address, 0) {
		return nil, constant.ErrInvalidFundRequest
	}
	return s.submit(ctx, entity.FundRequest{MemberID: memberID, Kind: constant.TxTypeWithdraw, Asset: req.Asset, ClientID: req.ClientID, Address: address}, req.Amount)
}

func (s *Service) submit(ctx context.Context, r entity.FundRequest, raw string) (*entity.FundRequest, error) {
	if r.MemberID <= 0 || !fundClientID.MatchString(r.ClientID) || r.Asset == "" || len(r.Asset) > constant.MaxFundAssetBytes || !fundAmount.MatchString(raw) {
		return nil, constant.ErrInvalidFundRequest
	}
	amount, err := decimal.NewFromString(raw)
	if err != nil || !amount.IsPositive() {
		return nil, constant.ErrInvalidFundRequest
	}
	r.Amount = amount
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Serialize client ID reuse across assets, including a deposit/withdrawal race.
		if err := lockMember(tx, r.MemberID); err != nil {
			return err
		}
		var old entity.FundRequest
		res := tx.Where("member_id=? AND client_id=?", r.MemberID, r.ClientID).Limit(1).Find(&old)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected > 0 {
			if old.Kind != r.Kind || old.Asset != r.Asset || old.Address != r.Address || !old.Amount.Equal(amount) {
				return constant.ErrFundConflict
			}
			r = old
			return nil
		}
		if err := requireOpened(tx, r.MemberID, constant.AccountTypeFunding); err != nil {
			return err
		}
		if err := checkFundingAsset(tx, r.Asset, amount); err != nil {
			return err
		}
		acc, err := lockFunding(tx, r.MemberID, r.Asset)
		if err != nil {
			return err
		}
		if !acc.Enable {
			return constant.ErrFundingDisabled
		}
		r.AccountID = acc.ID
		r.Status = constant.FundStatusPending
		r.CreatedAt = time.Now().UnixMilli()
		if r.Kind == constant.TxTypeWithdraw {
			if acc.Available.LessThan(amount) {
				return constant.ErrAccountInsufficientBalance
			}
			acc.Available = acc.Available.Sub(amount)
			acc.Frozen = acc.Frozen.Add(amount)
			if err := saveFunding(tx, acc, r.CreatedAt); err != nil {
				return err
			}
		}
		return tx.Create(&r).Error
	})
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func lockAssetStep(tx *gorm.DB, symbol string) (decimal.Decimal, error) {
	var asset entity.Asset
	if err := tx.Select("symbol", "enabled", "step").Clauses(clause.Locking{Strength: "SHARE"}).Where("symbol=?", symbol).First(&asset).Error; err != nil {
		return decimal.Zero, err
	}
	if !asset.Enabled {
		return decimal.Zero, constant.ErrFundingDisabled
	}
	if !asset.Step.IsPositive() {
		return decimal.Zero, constant.ErrInvalidNumber
	}
	return asset.Step, nil
}

func checkFundingAsset(tx *gorm.DB, symbol string, amount decimal.Decimal) error {
	step, err := lockAssetStep(tx, symbol)
	if err != nil {
		return err
	}
	if !amount.Mod(step).IsZero() {
		return constant.ErrInvalidNumber
	}
	return nil
}

func lockFunding(tx *gorm.DB, memberID int64, asset string) (*entity.Account, error) {
	var acc entity.Account
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("member_id=? AND asset=? AND type=? AND NOT is_simulation", memberID, asset, constant.AccountTypeFunding).First(&acc).Error
	return &acc, err
}

func saveFunding(tx *gorm.DB, a *entity.Account, now int64) error {
	a.UpdatedAt = now
	return tx.Model(a).Select("balance", "available", "frozen", "updated_at").UpdateColumns(a).Error
}

// ApplyFundDecision runs inside the admin review transaction. The caller
// authorizes the reviewer and records the audit event before committing.
func ApplyFundDecision(tx *gorm.DB, id, adminID int64, approve bool, reason string) (*entity.FundRequest, error) {
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return nil, constant.ErrFundTransactionRequired
	}
	if id <= 0 || adminID <= 0 || !utf8.ValidString(reason) || utf8.RuneCountInString(reason) > constant.MaxFundReasonRunes || strings.ContainsRune(reason, 0) || (!approve && strings.TrimSpace(reason) == "") {
		return nil, constant.ErrInvalidFundRequest
	}
	var r entity.FundRequest
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&r, id).Error; err != nil {
		return nil, err
	}
	if r.Status != constant.FundStatusPending {
		return nil, constant.ErrFundReviewed
	}
	now := time.Now().UnixMilli()
	if approve {
		if err := requireOpened(tx, r.MemberID, constant.AccountTypeFunding); err != nil {
			return nil, err
		}
		if err := checkFundingAsset(tx, r.Asset, r.Amount); err != nil {
			return nil, err
		}
	}
	if !approve && r.Kind == constant.TxTypeWithdraw {
		if err := releaseWithdrawal(tx, &r, now); err != nil {
			return nil, err
		}
	}
	if approve {
		acc, err := lockFunding(tx, r.MemberID, r.Asset)
		if err != nil {
			return nil, err
		}
		if acc.ID != r.AccountID || !acc.Enable {
			return nil, constant.ErrFundingDisabled
		}
		delta := r.Amount
		switch r.Kind {
		case constant.TxTypeDeposit:
			acc.Available = acc.Available.Add(r.Amount)
		case constant.TxTypeWithdraw:
			if acc.Frozen.LessThan(r.Amount) {
				return nil, constant.ErrAccountInvalidFrozenAmount
			}
			acc.Frozen = acc.Frozen.Sub(r.Amount)
			delta = r.Amount.Neg()
		default:
			return nil, constant.ErrInvalidFundRequest
		}
		acc.Balance = acc.Balance.Add(delta)
		entry := entity.Transaction{
			AccountID: acc.ID, MemberID: r.MemberID, Asset: r.Asset,
			TxType: r.Kind, Amount: delta, Balance: acc.Balance,
			Status: constant.TxStatusCompleted, Message: fmt.Sprintf(constant.FundReferenceFormat, r.ID), CreatedAt: now,
		}
		if err := tx.Create(&entry).Error; err != nil {
			return nil, err
		}
		if err := saveFunding(tx, acc, now); err != nil {
			return nil, err
		}
	}
	r.Status = constant.FundStatusRejected
	if approve {
		r.Status = constant.FundStatusCompleted
	}
	r.ReviewerID = &adminID
	r.ReviewedAt = &now
	r.Reason = reason
	if err := tx.Model(&r).Select("status", "reviewer_id", "reviewed_at", "reason").Updates(&r).Error; err != nil {
		return nil, err
	}
	return &r, nil
}
