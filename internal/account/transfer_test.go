package account

import (
	"errors"
	"sync"
	"testing"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func transferMember(t *testing.T) (*Service, int64) {
	t.Helper()
	s, id := testMember(t)
	_, err := s.OpenAccount(t.Context(), id, OpenAccountReq{true, constant.AccountAgreementVersion})
	check(t, err)
	_, err = s.OpenContract(t.Context(), id, OpenAccountReq{true, constant.ContractAgreementVersion})
	check(t, err)
	check(t, s.db.Model(&entity.Account{}).Where("member_id=? AND type=? AND asset=?", id, constant.AccountTypeFunding, "USDT").Updates(map[string]any{"balance": 100, "available": 100}).Error)
	return s, id
}

func transferReq(from, to, amount string) TransferReq {
	return TransferReq{FromType: from, ToType: to, Amount: amount, Asset: "USDT", ClientID: uuid.NewString()}
}

func TestTransferInput(t *testing.T) {
	s := &Service{}
	for _, req := range []TransferReq{
		transferReq("spot", "spot", "1"), transferReq("spot", "simulation", "1"), transferReq("funding", "contract", "1e3"),
		{FromType: "spot", ToType: "contract", Asset: "ETH", Amount: "1", ClientID: "abc"},
		{FromType: "spot", ToType: "funding", Asset: "ETH", Amount: "1", ClientID: "abc", IsSim: true},
	} {
		if _, err := s.Transfer(t.Context(), 1, req); !errors.Is(err, constant.ErrInvalidTransfer) {
			t.Fatal(req, err)
		}
	}
}

func TestTransferRoutes(t *testing.T) {
	s, id := transferMember(t)
	ctx := t.Context()
	route := []string{"funding", "spot", "contract", "funding", "contract", "spot", "funding"}
	for i := 0; i < len(route)-1; i++ {
		req := transferReq(route[i], route[i+1], "100")
		max, err := s.TransferAvailable(ctx, id, req.FromType, req.ToType, req.Asset)
		check(t, err)
		if !max.Equal(decimal.NewFromInt(100)) {
			t.Fatal(max)
		}
		r, err := s.Transfer(ctx, id, req)
		check(t, err)
		if !r.FromAvailable.IsZero() || !r.ToAvailable.Equal(max) {
			t.Fatal(r)
		}
		if i == 0 {
			req.Amount = "99"
			if _, err := s.Transfer(ctx, id, req); !errors.Is(err, constant.ErrTransferConflict) {
				t.Fatal(err)
			}
		}
	}
	rows, n, err := s.ListTransfers(ctx, id, "USDT", 1, 10)
	check(t, err)
	if n != 6 || len(rows) != 6 {
		t.Fatal(rows)
	}
	var entries []entity.Transaction
	check(t, s.db.Where("member_id=?", id).Find(&entries).Error)
	if len(entries) != 12 {
		t.Fatal(len(entries))
	}
	sums := map[string]decimal.Decimal{}
	for _, e := range entries {
		sums[e.Message] = sums[e.Message].Add(e.Amount)
	}
	if len(sums) != 6 {
		t.Fatal(sums)
	}
	for _, net := range sums {
		if !net.IsZero() {
			t.Fatal(sums)
		}
	}
	if _, err = s.Transfer(ctx, id, transferReq("funding", "spot", "0.0001")); !errors.Is(err, constant.ErrInvalidNumber) {
		t.Fatal(err)
	}
	check(t, s.db.Model(&entity.AccountOpening{}).Where("member_id=? AND account_type=?", id, constant.AccountTypeSpot).Update("status", constant.AccountDisabled).Error)
	if _, err = s.Transfer(ctx, id, transferReq("funding", "spot", "1")); !errors.Is(err, constant.ErrAccountDisabled) {
		t.Fatal(err)
	}
}

func TestTransferRace(t *testing.T) {
	s, id := transferMember(t)
	ctx := t.Context()
	req := transferReq("funding", "spot", "20")
	var wg sync.WaitGroup
	var results [8]error
	var ids [8]int64
	for i := range results {
		wg.Go(func() {
			r, e := s.Transfer(ctx, id, req)
			results[i] = e
			if r != nil {
				ids[i] = r.ID
			}
		})
	}
	wg.Wait()
	for i, e := range results {
		check(t, e)
		if ids[i] != ids[0] || ids[i] == 0 {
			t.Fatal(ids)
		}
	}
	var e1, e2 error
	wg.Go(func() {
		_, e1 = s.Withdraw(ctx, id, WithdrawReq{ClientID: "cash-out", Asset: "USDT", Address: "test", Amount: "60"})
	})
	wg.Go(func() { _, e2 = s.Transfer(ctx, id, transferReq("funding", "contract", "60")) })
	wg.Wait()
	if (e1 == nil) == (e2 == nil) || e1 != nil && !errors.Is(e1, constant.ErrAccountInsufficientBalance) || e2 != nil && !errors.Is(e2, constant.ErrTransferLimit) {
		t.Fatal(e1, e2)
	}
	a, e := s.GetAccount(ctx, id, "USDT", false, constant.AccountTypeFunding)
	check(t, e)
	if a.Available.String() != "20" || !a.Balance.Equal(a.Available.Add(a.Frozen)) {
		t.Fatal(a)
	}
}

func TestTransferRollback(t *testing.T) {
	s, id := transferMember(t)
	ctx := t.Context()
	// Force the second posting past NUMERIC(38,18) after the debit has been written.
	max := decimal.RequireFromString("99999999999999999999")
	check(t, s.db.Model(&entity.Account{}).Where("member_id=? AND type=? AND asset=?", id, constant.AccountTypeSpot, "USDT").Updates(map[string]any{"balance": max, "frozen": max}).Error)
	if _, err := s.Transfer(ctx, id, transferReq("funding", "spot", "1")); err == nil {
		t.Fatal("expected overflow")
	}
	src, err := s.GetAccount(ctx, id, "USDT", false, constant.AccountTypeFunding)
	check(t, err)
	if src.Available.String() != "100" || !src.Available.Equal(src.Balance) {
		t.Fatal(src)
	}
	for _, model := range []any{&entity.Transaction{}, &entity.Transfer{}} {
		var count int64
		check(t, s.db.Model(model).Where("member_id=?", id).Count(&count).Error)
		if count != 0 {
			t.Fatal("partial transfer", model)
		}
	}
}

func TestTransferRechecksRisk(t *testing.T) {
	s, id := transferMember(t)
	ctx := t.Context()
	// Keep mark changes and the artificial position private to this transaction.
	tx := s.db.Begin()
	check(t, tx.Error)
	defer tx.Rollback()
	s = NewService(tx, s.cfg, nil)
	s.cfg.Exchange.Symbols = []string{"ETHUSDT", "ETH/USDT"}
	s.cfg.Exchange.Indexes = map[string]string{"ETHUSDT": "ETH/USDT"}
	_, err := s.Transfer(ctx, id, transferReq("funding", "contract", "90"))
	check(t, err)
	a, err := s.GetAccount(ctx, id, "USDT", false, constant.AccountTypeContract)
	check(t, err)
	check(t, tx.Model(a).Updates(map[string]any{"available": 60, "frozen": 10, "margin": 20}).Error)
	pos := entity.Position{PositionID: uuid.NewString(), AccountID: a.ID, Symbol: "ETHUSDT", PositionSide: "long", MarginMode: "cross", Amount: decimal.NewFromInt(1), EntryPrice: decimal.NewFromInt(105), Margin: decimal.NewFromInt(20), Leverage: decimal.NewFromInt(5)}
	check(t, tx.Create(&pos).Error)
	mark := func(at int64) {
		check(t, tx.Model(&entity.Instrument{}).Where("symbol=?", pos.Symbol).Updates(map[string]any{"mark_price": 100, "mark_at": at}).Error)
	}
	mark(time.Now().UnixMilli())
	req := transferReq("contract", "spot", "55")
	max, err := s.TransferAvailable(ctx, id, req.FromType, req.ToType, req.Asset)
	check(t, err)
	if max.String() != "55" {
		t.Fatal(max)
	}
	mark(time.Now().Add(-time.Minute).UnixMilli())
	if _, err := s.Transfer(ctx, id, req); !errors.Is(err, constant.ErrTransferMarkUnavailable) {
		t.Fatal(err)
	}
	_, err = s.Transfer(ctx, id, transferReq("funding", "contract", "5"))
	check(t, err)
	mark(time.Now().UnixMilli())
	check(t, tx.Model(&pos).Update("liquidating", true).Error)
	if _, err := s.Transfer(ctx, id, req); !errors.Is(err, constant.ErrTransferLimit) {
		t.Fatal(err)
	}
	check(t, tx.Model(&pos).Update("liquidating", false).Error)
	check(t, tx.Model(a).Update("deficit", 1).Error)
	if _, err := s.Transfer(ctx, id, req); !errors.Is(err, constant.ErrTransferLimit) {
		t.Fatal(err)
	}
	check(t, tx.Model(a).Update("deficit", 0).Error)
	_, err = s.Transfer(ctx, id, req)
	check(t, err)
	end, err := s.GetAccount(ctx, id, "USDT", false, constant.AccountTypeContract)
	check(t, err)
	if end.Available.String() != "10" || end.Margin.String() != "20" || end.Frozen.String() != "10" || end.Balance.String() != "40" {
		t.Fatal(end)
	}
}
