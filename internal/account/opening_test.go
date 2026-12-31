package account

import (
	"errors"
	"os"
	"sync"
	"testing"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/database"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func testMember(t *testing.T) (*Service, int64) {
	t.Helper()
	if os.Getenv("EXCHANGE_API_TEST") != "1" || os.Getenv("EXCHANGE_PG_USER") != "exchange_dev" {
		t.Skip("use make test-integration")
	}
	t.Chdir("../..")
	cfg := config.Load("test", "")
	if cfg.PostgresConfig.Host != "127.0.0.1" || cfg.PostgresConfig.Database != "postgres" {
		t.Fatal("development database required")
	}
	db, err := database.Open(cfg.PostgresConfig)
	check(t, err)
	pool, err := db.DB()
	check(t, err)
	t.Cleanup(func() { pool.Close() })
	name := "opening-" + uuid.NewString()
	m := entity.Member{Username: name, Email: name + "@example.test"}
	check(t, db.Create(&m).Error)
	t.Cleanup(func() {
		check(t, db.Transaction(func(tx *gorm.DB) error {
			for _, model := range []any{&entity.Transaction{}, &entity.Transfer{}, &entity.FundRequest{}, &entity.AccountOpening{}, &entity.Account{}} {
				if err := tx.Where("member_id=?", m.ID).Delete(model).Error; err != nil {
					return err
				}
			}
			return tx.Delete(&m).Error
		}))
	})
	return NewService(db, cfg, nil), m.ID
}

func TestAgreementRequired(t *testing.T) {
	s := &Service{}
	for _, req := range []OpenAccountReq{{Accepted: true}, {AgreementVersion: constant.ContractAgreementVersion}, {Accepted: true, AgreementVersion: "old"}} {
		if _, err := s.OpenAccount(t.Context(), 1, req); !errors.Is(err, constant.ErrAgreementRequired) {
			t.Fatal(err)
		}
		if _, err := s.OpenContract(t.Context(), 1, req); !errors.Is(err, constant.ErrAgreementRequired) {
			t.Fatal(err)
		}
	}
}

func TestOpening(t *testing.T) {
	s, id := testMember(t)
	ctx := t.Context()
	basic := OpenAccountReq{true, constant.AccountAgreementVersion}
	contract := OpenAccountReq{true, constant.ContractAgreementVersion}
	_, err := s.InitializeSimulation(id)
	check(t, err)
	status, err := s.AccountStatus(ctx, id)
	check(t, err)
	if !status.SimulationOpened || status.FundingOpened || status.SpotOpened || status.ContractOpened {
		t.Fatal(status)
	}
	if _, err = s.OpenContract(ctx, id, contract); !errors.Is(err, constant.ErrAccountNotOpened) {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var results [8]error
	for i := range results {
		wg.Go(func() { _, results[i] = s.OpenAccount(ctx, id, basic) })
	}
	wg.Wait()
	for _, e := range results {
		check(t, e)
	}
	status, err = s.AccountStatus(ctx, id)
	check(t, err)
	if !status.FundingOpened || !status.SpotOpened || status.ContractOpened || len(status.Openings) != 2 {
		t.Fatal(status)
	}
	first := status.Openings[0]
	if first.AgreementVersion == nil || *first.AgreementVersion != basic.AgreementVersion {
		t.Fatal(first)
	}
	status, err = s.OpenContract(ctx, id, contract)
	check(t, err)
	if !status.ContractOpened || len(status.Openings) != 3 {
		t.Fatal(status)
	}
	var assets int64
	check(t, s.db.Model(&entity.Asset{}).Where("enabled").Count(&assets).Error)
	for _, kind := range []string{constant.AccountTypeFunding, constant.AccountTypeSpot, constant.AccountTypeContract} {
		rows, n, e := s.ListAccounts(ctx, id, false, kind)
		check(t, e)
		if kind == constant.AccountTypeContract {
			if n != 1 || rows[0].Asset != constant.ContractAsset {
				t.Fatal(rows)
			}
		} else if n != assets {
			t.Fatal(rows)
		}
		for _, a := range rows {
			if !a.Enable || !a.Balance.IsZero() || !a.Available.IsZero() {
				t.Fatal(a)
			}
		}
	}
	a, err := s.GetAccount(ctx, id, "USDT", false, constant.AccountTypeSpot)
	check(t, err)
	check(t, s.db.Model(a).Updates(map[string]any{"balance": 7, "available": 7, "enable": false}).Error)
	status, err = s.OpenAccount(ctx, id, basic)
	check(t, err)
	after, err := s.GetAccount(ctx, id, "USDT", false, constant.AccountTypeSpot)
	check(t, err)
	if after.Enable || after.Balance.String() != "7" || after.ID != a.ID {
		t.Fatal(after)
	}
	for _, o := range status.Openings {
		if o.AccountType == first.AccountType && o.OpenedAt != first.OpenedAt {
			t.Fatal(o)
		}
	}
	check(t, s.db.Model(&entity.AccountOpening{}).Where("member_id=? AND account_type=?", id, constant.AccountTypeSpot).Update("status", constant.AccountDisabled).Error)
	if _, err = s.OpenAccount(ctx, id, basic); !errors.Is(err, constant.ErrAccountDisabled) {
		t.Fatal(err)
	}
}
