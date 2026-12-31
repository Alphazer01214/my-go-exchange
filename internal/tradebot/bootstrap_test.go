package tradebot

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"my-go-exchange/internal/account"
	"my-go-exchange/internal/admin"
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/auth"
	platformconfig "my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/database"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
)

func TestInitialFundsConfig(t *testing.T) {
	data, err := os.ReadFile("../../config/tradebot.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var c config
	if err = yaml.Unmarshal(data, &c); err != nil {
		t.Fatal(err)
	}
	if err = validateAllocations(c.InitialFunds); err != nil {
		t.Fatal(err)
	}
	if len(c.InitialFunds) == 0 || !c.InitialFunds[0].Spot.IsPositive() || !c.InitialFunds[0].Contract.IsPositive() {
		t.Fatal(c.InitialFunds)
	}
}

func TestMemberFundingFlow(t *testing.T) {
	if os.Getenv("EXCHANGE_API_TEST") != "1" || os.Getenv("EXCHANGE_PG_USER") != "exchange_dev" {
		t.Skip("use make test-integration")
	}
	t.Chdir("../..")
	cfg := platformconfig.Load("test", "")
	if cfg.PostgresConfig.Host != "127.0.0.1" || cfg.PostgresConfig.Database != "postgres" {
		t.Fatal("only use development database")
	}
	db, err := database.Open(cfg.PostgresConfig)
	if err != nil {
		t.Fatal(err)
	}
	pool, _ := db.DB()
	defer pool.Close()
	for _, name := range []string{"member-" + uuid.NewString(), "tradebot0001"} {
		t.Run(name, func(t *testing.T) {
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			tx := db.Begin()
			check(tx.Error)
			defer tx.Rollback()
			m := entity.Member{Username: name, Email: name + "@example.test"}
			check(tx.Create(&m).Error)
			reviewer := entity.Admin{Username: uuid.NewString(), Enabled: true, PasswordHash: "invalid-test-hash"}
			check(tx.Create(&reviewer).Error)
			svc := account.NewService(tx, cfg, nil)
			router := gin.New()
			account.NewApi(cfg, svc).RegisterRoutes(router)
			token, err := auth.GenerateToken(cfg.JWTConfig.Secret, m.ID, constant.RoleUser, time.Minute)
			check(err)
			b := &bot{c: config{Host: "127.0.0.1", InitialFunds: []allocation{{Asset: "USDT", Spot: integer(60), Contract: integer(40)}}}, pool: make(chan struct{}, 1)}
			b.requests.rate = 2000
			b.http = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				if r.Header.Get("Authorization") != "Bearer "+token || r.URL.Query().Get("is_sim") != "false" {
					t.Fatal("missing user identity")
				}
				w := httptest.NewRecorder()
				router.ServeHTTP(w, r)
				return w.Result(), nil
			})}
			u := &user{b: b, name: name, s: session{Token: token, Renew: time.Now().Add(time.Minute)}}
			u.s.Member.ID = m.ID
			ctx := t.Context()
			for _, prefix := range []string{"", "/api/v1"} {
				req := httptest.NewRequest("POST", prefix+"/accounts/test/fund?is_sim=false", nil)
				req.Header.Set("Authorization", "Bearer "+token)
				w := httptest.NewRecorder()
				router.ServeHTTP(w, req)
				if w.Code != 404 {
					t.Fatalf("unexpected grant route %d", w.Code)
				}
			}
			for range 2 {
				ready, err := u.prepare(ctx)
				check(err)
				if ready {
					t.Fatal("deposit available before approval")
				}
			}
			rows, n, err := svc.ListFundRequests(ctx, m.ID, constant.TxTypeDeposit, "USDT", 1, 10)
			check(err)
			if n != 1 || rows[0].Amount.String() != "100" || rows[0].Status != constant.FundStatusPending {
				t.Fatal(rows)
			}
			var count int64
			check(tx.Model(&entity.Account{}).Where("member_id=? AND balance<>0", m.ID).Count(&count).Error)
			if count != 0 {
				t.Fatal("initial credit without approval")
			}

			if err = u.call(ctx, "/accounts/transfer", object{"asset": "USDT", "from_type": "funding", "to_type": "spot", "amount": "1", "client_id": "premature"}, nil); status(err) != 400 {
				t.Fatal(err)
			}
			_, err = admin.NewService(tx).Review(ctx, reviewer.ID, rows[0].ID, true, admin.ReviewReq{})
			check(err)
			for range 2 {
				ready, err := u.prepare(ctx)
				check(err)
				if !ready {
					t.Fatal("approved member not ready")
				}
			}
			for kind, want := range map[string]string{"spot": "60", "contract": "40", "funding": "0"} {
				a, err := svc.GetAccount(ctx, m.ID, "USDT", false, kind)
				check(err)
				if a.Available.String() != want {
					t.Fatal(kind, a.Available)
				}
			}
			_, n, err = svc.ListTransfers(ctx, m.ID, "USDT", 1, 10)
			check(err)
			if n != 2 {
				t.Fatal("duplicate allocation", n)
			}
		})
	}
}
