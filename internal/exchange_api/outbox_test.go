package exchange_api

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"my-go-exchange/internal/account"
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/database"
)

type retryPublisher struct{ topics []string }

func (p *retryPublisher) Publish(ctx context.Context, topic, key string, value interface{}) error {
	p.topics = append(p.topics, topic)
	if len(p.topics) == 1 {
		return errors.New("broker unavailable")
	}
	return nil
}

// Create a private database so parallel submissions commit on separate connections.
func TestConcurrentSimulation(t *testing.T) {
	if os.Getenv("EXCHANGE_API_TEST") != "1" || os.Getenv("EXCHANGE_PG_USER") != "exchange_dev" {
		t.Skip("requires the isolated dev cluster")
	}
	t.Chdir("../..")
	cfg := config.Load("test", "")
	if cfg.PostgresConfig.Host != "127.0.0.1" {
		t.Fatal("local dev cluster required")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	admin, err := database.Open(cfg.PostgresConfig)
	check(err)
	pool, err := admin.DB()
	check(err)
	defer pool.Close()
	name := "test_exchange_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	check(admin.Exec("CREATE DATABASE " + name).Error)
	defer func() { check(admin.Exec("DROP DATABASE " + name).Error) }()
	cfg.PostgresConfig.Database = name
	db, err := database.Open(cfg.PostgresConfig)
	check(err)
	conn, err := db.DB()
	check(err)
	defer conn.Close()
	ddl, err := os.ReadFile("sql/init.sql")
	check(err)
	check(db.Exec(string(ddl)).Error)
	m := entity.Member{Email: "a@b.test", Username: "user"}
	check(db.Create(&m).Error)
	accounts := account.NewService(db, cfg, nil)
	pub := &retryPublisher{}
	s := NewService(db, cfg, pub)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := accounts.InitializeSimulation(m.ID); err != nil {
				t.Error(err)
				return
			}
			_, err := s.Spot(m.ID, PlaceSpotOrderReq{ClientID: 10, IsSim: true, Symbol: "BTC/USDT", OrderType: "limit", OrderSide: "buy", Price: "100", Amount: "1000"})
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	a, err := accounts.GetAccount(t.Context(), m.ID, "USDT", true, constant.InstrumentTypeSpot)
	check(err)
	if a.Balance.String() != "100000" || a.Frozen.String() != "1000.1" {
		t.Fatal(a)
	}
	orders, err := s.ListOpen(t.Context(), m.ID, "", true)
	check(err)
	if len(orders) != 1 {
		t.Fatal(orders)
	}
	check(s.CancelOrder(m.ID, orders[0].OrderID))
	if _, err = s.dispatchOne(t.Context()); err == nil {
		t.Fatal("expected broker failure")
	}
	for range 2 {
		sent, err := s.dispatchOne(t.Context())
		check(err)
		if !sent {
			t.Fatal("lost outbox record")
		}
	}
	sent, err := s.dispatchOne(t.Context())
	check(err)
	if sent || len(pub.topics) != 3 || pub.topics[0] != constant.TopicPlaceOrder || pub.topics[1] != constant.TopicPlaceOrder || pub.topics[2] != constant.TopicCancelOrder {
		t.Fatal(pub.topics)
	}
}
