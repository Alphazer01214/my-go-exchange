//go:build cgo

package settlement

import (
	"context"
	"errors"
	"my-go-exchange/internal/matching"
	"testing"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"github.com/shopspring/decimal"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type executions []entity.SimulationEvent

func (events *executions) Publish(_ context.Context, topic, key string, value interface{}) error {
	ev := value.(*entity.SimulationEvent)
	if topic != constant.TopicSimulationExecution || key != ev.OrderID {
		panic("incorrect execution routing")
	}
	*events = append(*events, *ev)
	return nil
}

func TestQuoteEngineToSettlement(t *testing.T) {
	ctx := t.Context()
	s := simulator(t, "buy")
	var order entity.Order
	must(t, s.db.First(&order).Error)
	var events executions
	qe := matching.NewQuoteEngine(&entity.Instrument{Symbol: order.Symbol, Type: "spot"}, &events)
	go qe.Run(ctx)
	must(t, qe.Submit(ctx, &order))
	must(t, qe.UpdateQuote(ctx, &entity.Quote{
		Symbol: order.Symbol, Seq: 1, AskPrice: num("98"), AskAmount: num("4"), Timestamp: time.Now().UnixMilli(),
	}))
	must(t, qe.Cancel(ctx, &order))
	if len(events) != 2 {
		t.Fatal(events)
	}
	for i := range events {
		_, err := s.processSimulation(ctx, &events[i])
		must(t, err)
	}
	balance(t, s, 3, "614.08", "614.08", "0")
	balance(t, s, 4, "4", "4", "0")
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func num(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func settlementDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	must(t, err)
	sqlDB, err := db.DB()
	must(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { sqlDB.Close() })
	for _, schema := range []string{"accounts", "exchange"} {
		must(t, db.Exec("ATTACH DATABASE ':memory:' AS "+schema).Error)
	}
	// SQLite's GORM migrator creates indexes in main instead of the attached schema.
	must(t, db.Exec(`CREATE TABLE exchange."order" (
		id INTEGER PRIMARY KEY, order_id TEXT UNIQUE, account_id INTEGER, member_id INTEGER, client_id INTEGER,
		is_simulation BOOLEAN, symbol TEXT, order_type TEXT, order_side TEXT, instrument_type TEXT,
		position_side TEXT, position_margin_mode TEXT, margin TEXT, leverage TEXT,
		status TEXT, price TEXT, base_amount TEXT, remain_amount TEXT, quote_amount TEXT,
		simulation_fee_rate TEXT, fee_rate TEXT, cancel_remain_amount TEXT, turnover TEXT, fee TEXT, created_at INTEGER, updated_at INTEGER,
		completed_at INTEGER, cancelled_at INTEGER, expired_at INTEGER)`).Error)
	// SQLite NUMERIC affinity can round decimal strings through float64.
	// Keep exact balances and ledger amounts for decimal.Equal assertions.
	must(t, db.Exec(`CREATE TABLE accounts.account (
		id INTEGER PRIMARY KEY, member_id INTEGER, type TEXT, asset TEXT, is_simulation BOOLEAN,
		balance TEXT, available TEXT, frozen TEXT, margin TEXT, deficit TEXT, enable BOOLEAN,
		created_at INTEGER, updated_at INTEGER, UNIQUE(member_id,type,asset,is_simulation))`).Error)
	must(t, db.Exec(`CREATE TABLE accounts."transaction" (
		id INTEGER PRIMARY KEY, member_id INTEGER, account_id INTEGER, asset TEXT, tx_type TEXT,
		amount TEXT, fee TEXT, balance TEXT, message TEXT, remark TEXT, status TEXT, created_at INTEGER)`).Error)
	for _, model := range []any{&entity.TradeDetail{}, &entity.Instrument{}} {
		must(t, db.Migrator().CreateTable(model))
	}
	return db
}

func simulator(t *testing.T, side string) *Service {
	t.Helper()
	db := settlementDB(t)
	inst := entity.Instrument{Symbol: "BTCUSDT", Type: "spot", BaseAsset: "BTC", QuoteAsset: "USDT"}
	must(t, db.Create(&inst).Error)
	o := entity.Order{OrderID: "o", AccountID: 3, MemberID: 1, IsSimulation: true, Symbol: inst.Symbol, OrderType: "limit", OrderSide: side, InstrumentType: "spot", Status: "new", Price: num("100"), BaseAmount: num("10"), RemainAmount: num("10"), QuoteAmount: num("1000"), SimulationFeeRate: num("0.01")}
	must(t, db.Create(&o).Error)
	asset, frozen := "USDT", num("1010")
	if side == "sell" {
		asset, frozen = "BTC", num("10")
	}
	for id := int64(1); id <= 3; id++ {
		a := entity.Account{ID: id, MemberID: 1, Asset: asset, Type: "spot", IsSimulation: id != 1, Frozen: frozen, Balance: frozen}
		if id == 2 {
			a.Type = "contract"
		}
		must(t, db.Create(&a).Error)
	}
	return NewService(db, nil, nil)
}

func fill(id string, seq int64, price, qty string) *entity.SimulationEvent {
	return &entity.SimulationEvent{TradeID: id, OrderID: "o", OrderSeq: seq, EventType: constant.TopicSimulationEventFill, Symbol: "BTCUSDT", Price: num(price), Amount: num(qty), Turnover: num(price).Mul(num(qty)), Timestamp: 100 + seq}
}

func balance(t *testing.T, s *Service, id int, bal, available, frozen string) {
	t.Helper()
	var a entity.Account
	must(t, s.db.First(&a, id).Error)
	if !a.Balance.Equal(num(bal)) || !a.Available.Equal(num(available)) || !a.Frozen.Equal(num(frozen)) {
		t.Fatalf("unexpected account %+v", a)
	}
}

func TestSimulationPartialBuyAndCancel(t *testing.T) {
	s := simulator(t, "buy")
	ctx := t.Context()
	ev := fill("a", 1, "98", "4")
	for range 2 {
		o, err := s.processSimulation(ctx, ev)
		must(t, err)
		if o.Status != "partial" || o.RemainAmount.String() != "6" || o.Fee.String() != "3.92" {
			t.Fatal(o)
		}
	}
	balance(t, s, 3, "614.08", "8.08", "606")
	balance(t, s, 4, "4", "4", "0")
	c := fill("c", 2, "0", "6")
	c.EventType = constant.TopicSimulationEventCancel
	for range 2 {
		o, err := s.processSimulation(ctx, c)
		must(t, err)
		if o.Status != "cancelled" || o.CancelledAt != 102 {
			t.Fatal(o)
		}
	}
	balance(t, s, 3, "614.08", "614.08", "0")
	for _, id := range []int{1, 2} {
		balance(t, s, id, "1010", "0", "1010")
	}
	var count int64
	must(t, s.db.Model(&entity.TradeDetail{}).Count(&count).Error)
	if count != 1 {
		t.Fatal(count)
	}
}

func TestSimulationSell(t *testing.T) {
	s := simulator(t, "sell")
	for i, ev := range []*entity.SimulationEvent{fill("a", 1, "105", "3"), fill("b", 2, "100", "7")} {
		o, err := s.processSimulation(t.Context(), ev)
		must(t, err)
		if i == 1 && (o.Status != "filled" || !o.RemainAmount.IsZero() || o.Fee.String() != "10.15" || o.CompletedAt != 102) {
			t.Fatal(o)
		}
	}
	balance(t, s, 3, "0", "0", "0")
	balance(t, s, 4, "1004.85", "1004.85", "0")
}

func TestSimulationRejectsInvalidExecution(t *testing.T) {
	s := simulator(t, "buy")
	for _, ev := range []*entity.SimulationEvent{fill("a", 2, "100", "1"), fill("b", 1, "101", "1"), fill("c", 1, "100", "11")} {
		if _, err := s.processSimulation(t.Context(), ev); !errors.Is(err, constant.ErrSettlementInconsistent) {
			t.Fatal(err)
		}
	}
	must(t, s.db.Model(&entity.Order{}).Where("order_id = ?", "o").Update("account_id", 1).Error)
	if _, err := s.processSimulation(t.Context(), fill("a", 1, "100", "10")); !errors.Is(err, constant.ErrSettlementInconsistent) {
		t.Fatal(err)
	}
	balance(t, s, 3, "1010", "0", "1010")
}

func TestSimulationRollback(t *testing.T) {
	s := simulator(t, "buy")
	must(t, s.db.Exec("CREATE TRIGGER exchange.fail_update BEFORE UPDATE ON \"order\" BEGIN SELECT RAISE(ABORT,'rollback'); END").Error)
	ev := fill("a", 1, "99", "10")
	if _, err := s.processSimulation(t.Context(), ev); err == nil {
		t.Fatal("expected database failure")
	}
	balance(t, s, 3, "1010", "0", "1010")
	must(t, s.db.Exec("DROP TRIGGER exchange.fail_update").Error)
	_, err := s.processSimulation(t.Context(), ev)
	must(t, err)
	balance(t, s, 3, "10.1", "10.1", "0")
	balance(t, s, 4, "10", "10", "0")
}
