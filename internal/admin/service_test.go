package admin

import (
	"errors"
	"os"
	"sync"
	"testing"

	"my-go-exchange/internal/account"
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/database"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// Real committed rows allow separate PostgreSQL connections to race. Scope
// cleanup to this test's generated IDs in the isolated development cluster.
func TestManualFunding(t *testing.T) {
	if os.Getenv("EXCHANGE_API_TEST") != "1" || os.Getenv("EXCHANGE_PG_USER") != "exchange_dev" {
		t.Skip("use make test-integration")
	}
	t.Chdir("../..")
	cfg := config.Load("test", "")
	if cfg.PostgresConfig.Host != "127.0.0.1" || cfg.PostgresConfig.Database != "postgres" {
		t.Fatal("development database required")
	}
	db, err := database.Open(cfg.PostgresConfig)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(err)
	pool, err := db.DB()
	check(err)
	t.Cleanup(func() { pool.Close() })
	name := "review-" + uuid.NewString()
	m := entity.Member{Username: name, Email: name + "@example.test"}
	reviewer := entity.Admin{Username: name, PasswordHash: "disabled-test-hash", Enabled: true}
	check(db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&m).Error; err != nil {
			return err
		}
		if err := tx.Create(&reviewer).Error; err != nil {
			return err
		}
		if err := tx.Create(&entity.AccountOpening{MemberID: m.ID, AccountType: constant.AccountTypeFunding, Status: constant.AccountOpened}).Error; err != nil {
			return err
		}
		return tx.Create(&[]entity.Account{
			{MemberID: m.ID, Type: "contract", Asset: "USDT", Enable: true},
			{MemberID: m.ID, Type: "spot", Asset: "USDT", IsSimulation: true, Enable: true},
			{MemberID: m.ID, Type: constant.AccountTypeFunding, Asset: "USDT", Enable: true},
			{MemberID: m.ID, Type: "spot", Asset: "USDT", Enable: true},
		}).Error
	}))
	aid := reviewer.ID
	t.Cleanup(func() {
		if err := db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Where("admin_id=?", aid).Delete(&entity.AdminOperationLog{}).Error; err != nil {
				return err
			}
			for _, model := range []any{&entity.Transaction{}, &entity.FundRequest{}, &entity.AccountOpening{}, &entity.Account{}} {
				if err := tx.Where("member_id=?", m.ID).Delete(model).Error; err != nil {
					return err
				}
			}
			if err := tx.Delete(&reviewer).Error; err != nil {
				return err
			}
			return tx.Delete(&m).Error
		}); err != nil {
			t.Error(err)
		}
	})
	ctx := t.Context()
	funds := account.NewService(db, cfg, nil)
	admin := NewService(db)
	assertFunds := func(balance, available, frozen int64) {
		t.Helper()
		a, err := funds.GetAccount(ctx, m.ID, "USDT", false, constant.AccountTypeFunding)
		check(err)
		if !a.Balance.Equal(decimal.NewFromInt(balance)) || !a.Available.Equal(decimal.NewFromInt(available)) || !a.Frozen.Equal(decimal.NewFromInt(frozen)) {
			t.Fatalf("unexpected funding account: %+v", a)
		}
	}
	check(db.Transaction(func(tx *gorm.DB) error {
		spot, err := account.LockAccount(tx, m.ID, "USDT", false)
		if err != nil {
			return err
		}
		if spot.Type != "spot" || spot.IsSimulation {
			return errors.New("wrong account locked")
		}
		return nil
	}))
	deposit := account.DepositReq{ClientID: "d1", Asset: "USDT", Amount: "100"}
	d, err := funds.Deposit(ctx, m.ID, deposit)
	check(err)
	if d.Status != constant.FundStatusPending {
		t.Fatal(d)
	}
	assertFunds(0, 0, 0)
	if _, err = account.ApplyFundDecision(db, d.ID, aid, true, ""); err == nil {
		t.Fatal("accepted decision outside transaction")
	}
	check(db.Model(&reviewer).Update("enabled", false).Error)
	if _, err = admin.Review(ctx, aid, d.ID, true, ReviewReq{}); !errors.Is(err, constant.ErrAdminUnavailable) {
		t.Fatal(err)
	}
	check(db.Model(&reviewer).Update("enabled", true).Error)
	if _, err = admin.Review(ctx, aid, d.ID, false, ReviewReq{Reason: " "}); !errors.Is(err, constant.ErrInvalidFundRequest) {
		t.Fatal(err)
	}

	// Force a unique constraint failure on the last write to test atomic rollback.
	check(db.Create(&entity.AdminOperationLog{AdminID: aid, Action: constant.AdminActionFundReject, RequestID: &d.ID}).Error)
	if _, err = admin.Review(ctx, aid, d.ID, true, ReviewReq{}); err == nil {
		t.Fatal("expected audit conflict")
	}
	assertFunds(0, 0, 0)
	check(db.Where("admin_id=? and request_id=?", aid, d.ID).Delete(&entity.AdminOperationLog{}).Error)
	var wg sync.WaitGroup
	var results [8]error
	for i := range results {
		wg.Go(func() { _, results[i] = admin.Review(ctx, aid, d.ID, true, ReviewReq{}) })
	}
	wg.Wait()
	successes := 0
	for _, e := range results {
		if e == nil {
			successes++
		} else if !errors.Is(e, constant.ErrFundReviewed) {
			t.Fatal(e)
		}
	}
	if successes != 1 {
		t.Fatal(successes)
	}
	assertFunds(100, 100, 0)
	again, err := funds.Deposit(ctx, m.ID, deposit)
	check(err)
	if again.ID != d.ID || again.Status != constant.FundStatusCompleted {
		t.Fatal(again)
	}
	deposit.Amount = "101"
	if _, err = funds.Deposit(ctx, m.ID, deposit); !errors.Is(err, constant.ErrFundConflict) {
		t.Fatal(err)
	}
	deposit.Amount = "0.0001"
	deposit.ClientID = "too-small"
	if _, err = funds.Deposit(ctx, m.ID, deposit); !errors.Is(err, constant.ErrInvalidNumber) {
		t.Fatal(err)
	}
	w := account.WithdrawReq{Asset: "USDT", Amount: "70", Address: "test-account", ClientID: "w1"}
	var ids [8]int64
	for i := range ids {
		wg.Go(func() {
			r, e := funds.Withdraw(ctx, m.ID, w)
			results[i] = e
			if e == nil {
				ids[i] = r.ID
			}
		})
	}
	wg.Wait()
	for i, id := range ids {
		check(results[i])
		if id == 0 || id != ids[0] {
			t.Fatal(ids)
		}
	}
	assertFunds(100, 30, 70)
	w.ClientID = "w2"
	if _, err = funds.Withdraw(ctx, m.ID, w); !errors.Is(err, constant.ErrAccountInsufficientBalance) {
		t.Fatal(err)
	}
	rejected, err := admin.Review(ctx, aid, ids[0], false, ReviewReq{Reason: "incorrect destination"})
	check(err)
	if rejected.Status != constant.FundStatusRejected || rejected.Reason == "" {
		t.Fatal(rejected)
	}
	assertFunds(100, 100, 0)
	r, err := funds.Withdraw(ctx, m.ID, w)
	check(err)
	_, err = admin.Review(ctx, aid, r.ID, true, ReviewReq{})
	check(err)
	assertFunds(30, 30, 0)
	deposit.Amount = "1"
	deposit.ClientID = "d2"
	d, err = funds.Deposit(ctx, m.ID, deposit)
	check(err)
	_, err = admin.Review(ctx, aid, d.ID, false, ReviewReq{Reason: "not received"})
	check(err)
	assertFunds(30, 30, 0)
	entries, total, err := funds.ListTransactions(ctx, m.ID, "USDT", false, constant.AccountTypeFunding, 1, 10)
	check(err)
	if total != 2 || !entries[0].Amount.Equal(decimal.NewFromInt(-70)) || !entries[1].Amount.Equal(decimal.NewFromInt(100)) {
		t.Fatal(entries)
	}
	var n int64
	check(db.Model(&entity.AdminOperationLog{}).Where("admin_id=?", aid).Count(&n).Error)
	if n != 4 {
		t.Fatal("audit count", n)
	}
	history, count, err := funds.ListFundRequests(ctx, m.ID, constant.TxTypeWithdraw, "USDT", 1, 1)
	check(err)
	if count != 2 || len(history) != 1 || history[0].ID != r.ID || history[0].Status != constant.FundStatusCompleted {
		t.Fatal("withdrawal history", count, history)
	}
	check(db.Model(&entity.Account{}).Where("member_id=? and type<>? and (balance<>0 or frozen<>0)", m.ID, constant.AccountTypeFunding).Count(&n).Error)
	if n != 0 {
		t.Fatal("unrelated account changed")
	}

	// Both requests must serialize on the same pending withdrawal.
	w.ClientID, w.Amount = "cancel-race", "10"
	r, err = funds.Withdraw(ctx, m.ID, w)
	check(err)
	assertFunds(30, 20, 10)
	var cancelErr, approveErr error
	start := make(chan struct{})
	wg.Go(func() {
		<-start
		_, cancelErr = funds.CancelWithdrawal(ctx, m.ID, r.ID)
	})
	wg.Go(func() {
		<-start
		_, approveErr = admin.Review(ctx, aid, r.ID, true, ReviewReq{Kind: constant.TxTypeWithdraw})
	})
	close(start)
	wg.Wait()
	switch {
	case cancelErr == nil && errors.Is(approveErr, constant.ErrFundReviewed):
		assertFunds(30, 30, 0)
	case approveErr == nil && errors.Is(cancelErr, constant.ErrFundReviewed):
		assertFunds(20, 20, 0)
	default:
		t.Fatalf("cancel=%v approve=%v", cancelErr, approveErr)
	}
}
