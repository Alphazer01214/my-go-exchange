package settlement

import (
	"sort"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/spot"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func settleSpot(tx *gorm.DB, inst *entity.Instrument, buy, sell *entity.Order, tr *entity.TradeEvent) error {
	if inst.BaseAsset == "" || inst.QuoteAsset == "" || inst.BaseAsset == inst.QuoteAsset ||
		!tr.Price.Equal(tr.Price.Truncate(constant.DecimalScale)) || !tr.Amount.Equal(tr.Amount.Truncate(constant.DecimalScale)) ||
		(inst.AmountStep.IsPositive() && !tr.Amount.Mod(inst.AmountStep).IsZero()) ||
		(inst.PriceTick.IsPositive() && !tr.Price.Mod(inst.PriceTick).IsZero()) {
		return constant.ErrSettlementInconsistent
	}

	// Create missing receivers in a deterministic order, then lock all four rows
	// by primary key. Never substitute another account for the original payer.
	receivers := []entity.Account{
		{MemberID: buy.MemberID, Asset: inst.BaseAsset, Type: inst.Type, Enable: true, CreatedAt: tr.CreatedAt, UpdatedAt: tr.CreatedAt},
		{MemberID: sell.MemberID, Asset: inst.QuoteAsset, Type: inst.Type, Enable: true, CreatedAt: tr.CreatedAt, UpdatedAt: tr.CreatedAt},
	}
	sort.Slice(receivers, func(i, j int) bool { return receivers[i].MemberID < receivers[j].MemberID })
	if err := tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "member_id"}, {Name: "is_simulation"}, {Name: "type"}, {Name: "asset"}},
		DoNothing: true,
	}).Create(&receivers).Error; err != nil {
		return err
	}
	var accounts []entity.Account
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("type=? AND NOT is_simulation AND member_id IN ? AND asset IN ?", inst.Type, []int64{buy.MemberID, sell.MemberID}, []string{inst.BaseAsset, inst.QuoteAsset}).
		Order("id").Find(&accounts).Error; err != nil {
		return err
	}
	if len(accounts) != 4 {
		return constant.ErrSettlementInconsistent
	}
	for _, o := range []*entity.Order{buy, sell} {
		var paid, received *entity.Account
		spend := inst.BaseAsset
		if o.OrderSide == constant.OrderSideBuy {
			spend = inst.QuoteAsset
		}
		for i := range accounts {
			a := &accounts[i]
			if a.MemberID != o.MemberID {
				continue
			}
			if a.Asset == spend {
				paid = a
			} else {
				received = a
			}
		}
		if paid == nil || received == nil || paid.ID != o.AccountID {
			return constant.ErrSettlementInconsistent
		}
		if err := applySpotFill(tx, o, tr, paid, received); err != nil {
			return err
		}
	}
	return nil
}

func applySpotFill(tx *gorm.DB, o *entity.Order, tr *entity.TradeEvent, paid, received *entity.Account) error {
	before, err := spot.Reserve(o)
	if err != nil {
		return err
	}
	if paid.Frozen.LessThan(before) {
		return constant.ErrAccountInvalidFrozenAmount
	}
	fee := applyOrderFill(o, tr)
	after, err := spot.Reserve(o)
	if err != nil {
		return err
	}
	buy := o.OrderSide == constant.OrderSideBuy
	debit, credit := tr.Amount, tr.Turnover.Sub(fee)
	if buy {
		debit, credit = tr.Turnover.Add(fee), tr.Amount
	}
	refund := before.Sub(debit).Sub(after)
	if refund.IsNegative() || credit.IsNegative() || fee.IsNegative() {
		return constant.ErrSettlementInconsistent
	}
	paid.Balance = paid.Balance.Sub(debit)
	paid.Frozen = paid.Frozen.Sub(before).Add(after)
	paid.Available = paid.Available.Add(refund)
	received.Balance = received.Balance.Add(credit)
	received.Available = received.Available.Add(credit)

	if err := saveFill(tx, o, tr, fee, paid); err != nil {
		return err
	}
	for _, a := range []*entity.Account{paid, received} {
		if err := saveAccount(tx, a, o.UpdatedAt); err != nil {
			return err
		}
		line := entity.Transaction{MemberID: o.MemberID, AccountID: a.ID, Asset: a.Asset, TxType: constant.TxTypeExchange,
			Amount: credit, Balance: a.Balance, Message: tr.TradeID, CreatedAt: tr.CreatedAt, Status: constant.TxStatusCompleted}
		if a == paid {
			line.Amount = debit.Neg()
		}
		if (buy && a == paid) || (!buy && a == received) {
			line.Fee = fee
		}
		if err := tx.Create(&line).Error; err != nil {
			return err
		}
	}
	return nil
}
