package settlement

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"my-go-exchange/internal/account"
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/exchange_api"
	"my-go-exchange/internal/market"
	"my-go-exchange/internal/matching"
	"my-go-exchange/internal/member"
	"my-go-exchange/internal/platform/auth"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/database"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type simEvents []entity.SimulationEvent

func (e *simEvents) Publish(_ context.Context, _, _ string, v interface{}) error {
	*e = append(*e, *v.(*entity.SimulationEvent))
	return nil
}

// Run against a migrated development database. All application rows roll back.
func TestPostgresSimulationAPI(t *testing.T) {
	if os.Getenv("EXCHANGE_API_TEST") != "1" || os.Getenv("EXCHANGE_PG_USER") != "exchange_dev" {
		t.Skip("run scripts/dev-db.ps1 and set EXCHANGE_API_TEST=1")
	}
	t.Chdir("../..")
	cfg := config.Load("test", "")
	db, err := database.Open(cfg.PostgresConfig)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	defer sqlDB.Close()
	tx := db.Begin()
	defer tx.Rollback()
	r := gin.New()
	member.NewApi(cfg, member.NewService(cfg, tx)).RegisterRoutes(r)
	account.NewApi(cfg, account.NewService(tx, cfg, nil)).RegisterRoutes(r)
	exchange_api.NewApi(cfg, exchange_api.NewService(tx, cfg, nil)).RegisterRoutes(r)
	market.NewApi(cfg, market.NewService(tx, cfg, nil, nil, nil, nil), nil).RegisterRoutes(r)
	token := ""
	call := func(method, path, body string, status int) json.RawMessage {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s got %d want %d", path, w.Code, status)
		}
		if path == "/market/instruments" {
			return w.Body.Bytes()
		}
		var res struct {
			Data    json.RawMessage
			Code    int
			Message string
		}
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil || (status == 200 && res.Code != 0) || (status != 200 && res.Code != status) {
			t.Fatalf("%s %v %s", path, err, res.Message)
		}
		return res.Data
	}
	call("GET", "/accounts", "", 401)
	if !strings.Contains(string(call("GET", "/market/instruments", "", 200)), "BTC/USDT") {
		t.Fatal("no instruments")
	}
	name := "dev" + uuid.NewString()
	call("POST", "/member/register", fmt.Sprintf(`{"username":"%s","email":"%s@example.org","password":"test-only"}`, name, name), 200)
	raw := call("POST", "/member/login", fmt.Sprintf(`{"account":"%s","password":"test-only"}`, name), 200)
	var session struct {
		Token   string
		Refresh string `json:"refresh_token"`
		Member  entity.Member
	}
	if err := json.Unmarshal(raw, &session); err != nil {
		t.Fatal(err)
	}
	token = session.Token
	claim, err := auth.ParseToken(token, cfg.JWTConfig.Secret)
	if err != nil || time.Until(claim.ExpiresAt.Time) < time.Minute {
		t.Fatal("access token lifetime")
	}
	call("GET", "/member/me", "", 200)
	refresh := fmt.Sprintf(`{"refresh_token":"%s"}`, session.Refresh)
	rotated := call("POST", "/member/refresh", refresh, 200)
	call("POST", "/member/refresh", refresh, 401)
	if err := json.Unmarshal(rotated, &session); err != nil {
		t.Fatal(err)
	}
	token = session.Token
	for range 2 {
		call("POST", "/accounts/simulation/init", "{}", 200)
	}
	if !strings.Contains(string(call("GET", "/accounts/transactions", "", 200)), `"total":1`) {
		t.Fatal("duplicate grant")
	}
	if !strings.Contains(string(call("GET", "/accounts?is_sim=false", "", 200)), `"total":0`) {
		t.Fatal("simulation grant leaked into internal spot accounts")
	}
	call("POST", "/exchange/order/place/perpetual", "{}", 400)
	orderPath := "/exchange/order/place/spot"
	body := `{"client_id":111,"symbol":"BTC/USDT","order_type":"limit","order_side":"buy","price":"100","amount":"1000","is_sim":true}`
	call("POST", orderPath, strings.Replace(body, "true", "false", 1), 400)
	var o entity.Order
	if err := json.Unmarshal(call("POST", orderPath, body, 200), &o); err != nil || !o.IsSimulation {
		t.Fatal("not simulated")
	}
	if !strings.Contains(string(call("POST", orderPath, body, 200)), o.OrderID) {
		t.Fatal("idempotency failure")
	}
	call("POST", orderPath, strings.Replace(body, "1000", "1001", 1), 409)
	var count int64
	if err := tx.Table("exchange.order_outbox").Where("order_id=?", o.OrderID).Count(&count).Error; err != nil || count != 1 {
		t.Fatal("expected one durable command", err, count)
	}
	path := "/exchange/order/" + o.OrderID
	call("GET", path, "", 200)
	token, _ = auth.GenerateToken(cfg.JWTConfig.Secret, session.Member.ID+1000000, constant.RoleUser, time.Hour)
	call("GET", path, "", 404)
	call("GET", path+"/trades", "", 404)
	call("GET", "/exchange/order/history?member_id="+fmt.Sprint(session.Member.ID), "", 403)
	cancel := fmt.Sprintf(`{"order_id":"%s"}`, o.OrderID)
	call("POST", "/exchange/order/cancel", cancel, 404)
	token = session.Token
	var events simEvents
	ctx := t.Context()
	qe := matching.NewQuoteEngine(&entity.Instrument{Symbol: o.Symbol, Type: "spot"}, &events)
	go qe.Run(ctx)
	if err := qe.Submit(ctx, &o); err != nil {
		t.Fatal(err)
	}
	if err := qe.UpdateQuote(ctx, &entity.Quote{Symbol: o.Symbol, Seq: 1, Timestamp: time.Now().UnixMilli(), AskPrice: decimal.NewFromInt(98), AskAmount: decimal.NewFromInt(4)}); err != nil {
		t.Fatal(err)
	}
	call("POST", "/exchange/order/cancel", cancel, 200)
	if !strings.Contains(string(call("POST", "/exchange/order/cancel-all", `{"symbol":"BTC/USDT"}`, 200)), o.OrderID) {
		t.Fatal("pending order not found")
	}
	if err := qe.Cancel(ctx, &o); err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatal(events)
	}
	svc := NewService(tx, cfg, nil)
	for i := range events {
		for range 2 {
			if _, err := svc.processSimulation(ctx, &events[i]); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, p := range []string{"/exchange/trades", path + "/trades", "/exchange/order/history", "/exchange/order/cancelled"} {
		if !strings.Contains(string(call("GET", p, "", 200)), o.OrderID) {
			t.Fatal(p)
		}
	}
	if string(call("GET", "/exchange/order/open", "", 200)) != "[]" {
		t.Fatal("order still open")
	}
	if !strings.Contains(string(call("GET", "/accounts/transactions", "", 200)), `"total":3`) {
		t.Fatal("expected grant and two trade ledger entries")
	}
	var a entity.Account
	if err := json.Unmarshal(call("GET", "/accounts?asset=USDT", "", 200), &a); err != nil || !a.Frozen.IsZero() || a.Available.String() != "99607.9608" {
		t.Fatal(err, a)
	}
	logout := fmt.Sprintf(`{"refresh_token":"%s"}`, session.Refresh)
	call("POST", "/member/logout", logout, 200)
	call("POST", "/member/refresh", logout, 401)
}
