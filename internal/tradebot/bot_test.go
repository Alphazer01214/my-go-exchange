package tradebot

import (
	"os"
	"testing"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/database"

	"github.com/shopspring/decimal"
)

func TestQuotes(t *testing.T) {
	b := Bot{inst: entity.Instrument{PriceTick: decimal.New(1, -2)}, mid: decimal.NewFromInt(100), qty: decimal.NewFromInt(2)}
	for round := int64(0); round < 120; round++ {
		q := b.ladder(round)
		if len(q) != 8 || !q[0].price.LessThan(q[1].price) {
			t.Fatal(q)
		}
		for i, v := range q {
			if !v.price.IsPositive() || !v.price.Mod(b.inst.PriceTick).IsZero() || !v.qty.IsPositive() {
				t.Fatal(v)
			}
			if i > 1 && (i%2 == 0 && !v.price.LessThan(q[i-2].price) || i%2 == 1 && !v.price.GreaterThan(q[i-2].price)) {
				t.Fatal(q)
			}
		}
	}
}

// Use the existing development schema, rollback all orders and never send to Kafka.
func TestSpotOrders(t *testing.T) {
	if os.Getenv("EXCHANGE_API_TEST") != "1" || os.Getenv("EXCHANGE_PG_USER") != "exchange_dev" {
		t.Skip("use scripts/dev-db.ps1 and EXCHANGE_API_TEST=1")
	}
	t.Chdir("../..")
	cfg := config.Load("test", "")
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	if cfg.PostgresConfig.Host != "127.0.0.1" {
		t.Fatal("local dev cluster required")
	}
	admin, err := database.Open(cfg.PostgresConfig)
	check(err)
	pool, err := admin.DB()
	check(err)
	defer pool.Close()

	tx := admin.Begin()
	check(tx.Error)
	defer tx.Rollback()
	var ids []int64
	for range 2 {
		member := entity.Member{}
		check(tx.Create(&member).Error)
		ids = append(ids, member.ID)
		for _, asset := range []string{"BTC", "USDT"} {
			amount := decimal.NewFromInt(100000)
			check(tx.Create(&entity.Account{MemberID: member.ID, Type: "spot", Asset: asset, Balance: amount, Available: amount, Enable: true}).Error)
		}
	}
	// Use a private in-process config and the transaction's outbox. No command
	// can be seen by a running dispatcher before this transaction rolls back.
	cfg.Binance.Symbols = nil
	cfg.Exchange.Symbols = []string{"BTC/USDT"}
	topics := func() []string {
		t.Helper()
		var events []string
		check(tx.Table("exchange.order_outbox AS c").Joins(`JOIN exchange."order" AS o ON o.order_id=c.order_id`).
			Where("o.member_id IN ? AND NOT o.is_simulation AND o.symbol=?", ids, "BTC/USDT").Order("c.id").Pluck("c.topic", &events).Error)
		return events
	}
	b, err := New(tx, cfg, nil, "BTC/USDT", ids[0], ids[1], decimal.NewFromInt(100), decimal.NewFromInt(2))
	check(err)
	now := time.Now().Truncate(12 * time.Second).Add(constant.TradebotInterval)
	check(b.Step(t.Context(), now))
	events := topics()
	if len(events) != 9 {
		t.Fatalf("want eight quotes and an active order, got %v", events)
	}
	for _, topic := range events {
		if topic != constant.TopicPlaceOrder {
			t.Fatal(topic)
		}
	}
	check(b.Step(t.Context(), now.Add(constant.TradebotInterval)))
	events = topics()
	if len(events) != 10 || events[9] != constant.TopicCancelOrder {
		t.Fatal(events)
	}
	open, err := b.open(t.Context(), ids[0])
	check(err)
	if len(open) != 8 {
		t.Fatal(len(open))
	}
	check(b.Step(t.Context(), now.Add(4*time.Second)))
	// Pending cancels prevent replacement orders until settlement completes.
	events = topics()
	if len(events) != 12 || events[10] != constant.TopicCancelOrder || events[11] != constant.TopicCancelOrder {
		t.Fatal(events)
	}
}
