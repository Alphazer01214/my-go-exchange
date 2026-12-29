package account

import (
	"errors"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/database"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

func TestLocalGrantGates(t *testing.T) {
	var cfg config.Config
	cfg.PostgresConfig.Host = "localhost"
	a := NewApi(&cfg, nil)
	t.Setenv("EXCHANGE_TEST_FUND_KEY", strings.Repeat("a", 32))
	t.Setenv("EXCHANGE_INTERNAL_TRADING", "1")
	for _, test := range []struct {
		enabled, remote, key string
		want                 int
	}{
		{"0", "127.0.0.1:1234", "", 404},
		{"1", "127.0.0.1:1234", "wrong", 403},
		{"1", "192.0.2.1:1234", strings.Repeat("a", 32), 403},
	} {
		t.Setenv("EXCHANGE_TEST_FUND", test.enabled)
		r := gin.New()
		a.registerTestFund(r.Group("/accounts"))
		req := httptest.NewRequest("POST", "/accounts/test/fund", nil)
		req.RemoteAddr = test.remote
		req.Header.Set("X-Test-Fund-Key", test.key)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != test.want {
			t.Fatal(w.Code)
		}
	}
}

func TestGrantOnce(t *testing.T) {
	if os.Getenv("EXCHANGE_API_TEST") != "1" || os.Getenv("EXCHANGE_PG_USER") != "exchange_dev" {
		t.Skip("development DB required")
	}
	t.Chdir("../..")
	cfg := config.Load("test", "")
	db, err := database.Open(cfg.PostgresConfig)
	if err != nil {
		t.Fatal(err)
	}
	pool, _ := db.DB()
	defer pool.Close()
	tx := db.Begin()
	defer tx.Rollback()
	m := entity.Member{Username: "tradebot0999", Email: "tradebot0999@example.test"}
	if err = tx.Create(&m).Error; err != nil {
		t.Fatal(err)
	}
	if err = fundBot(tx, m.ID); err != nil {
		t.Fatal(err)
	}
	q := tx.Model(&entity.Account{}).Where("member_id=? AND type='spot' AND asset='USDT'", m.ID)
	if err = q.Updates(map[string]any{"balance": 7, "available": 7}).Error; err != nil {
		t.Fatal(err)
	}
	if err = fundBot(tx, m.ID); err != nil {
		t.Fatal(err)
	}
	var count int64
	if err = tx.Model(&entity.Transaction{}).Where("member_id=? AND tx_type='test_grant'", m.ID).Count(&count).Error; err != nil || count != 5 {
		t.Fatal(count, err)
	}
	var acc entity.Account
	if err = tx.Where("member_id=? AND type='spot' AND asset='USDT'", m.ID).First(&acc).Error; err != nil || !acc.Available.Equal(decimal.NewFromInt(7)) {
		t.Fatal(acc, err)
	}
	if err = tx.Model(&m).Update("username", "ordinary").Error; err != nil {
		t.Fatal(err)
	}
	if !errors.Is(fundBot(tx, m.ID), errNotBot) {
		t.Fatal("normal user received grant")
	}
}
