package binance

import (
	"context"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/simulation"
	"os"
	"testing"
	"time"
)

type probe struct {
	quote, depth, trade, ticker, kline bool
	stop                               context.CancelFunc
}

func (p *probe) Publish(_ context.Context, _ string, _ string, v interface{}) error {
	switch m := v.(type) {
	case entity.Quote:
		p.quote = m.AskPrice.IsPositive() && m.BidPrice.IsPositive()
	case entity.ExternalMarket:
		p.depth = p.depth || m.Bid != nil && m.Ask != nil
		p.trade = p.trade || len(m.Trades) > 0
		p.ticker = p.ticker || m.Ticker != nil
		p.kline = p.kline || m.KLine != nil
	}
	if p.quote && p.depth && p.trade && p.ticker && p.kline {
		p.stop()
	}
	return nil
}

func TestLiveSpot(t *testing.T) {
	if os.Getenv("BINANCE_LIVE_TEST") != "1" {
		t.Skip("opt-in public WebSocket smoke test")
	}
	t.Chdir("../../..")
	cfg := config.Load("simulation", "")
	if len(cfg.KafkaConfig.Brokers) == 0 || cfg.RedisConfig.Port == 0 || cfg.MongoConfig.Port == 0 || len(cfg.Binance.Symbols) == 0 {
		t.Fatal("incomplete market configuration")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	p := &probe{stop: cancel}
	c := New(cfg.Binance.Endpoint, simulation.Service{Bus: p})
	if err := c.Subscribe(ctx, cfg.Binance.Symbols[:1]); err != nil {
		t.Fatal(err)
	}
	if err := c.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if !p.quote || !p.depth || !p.trade || !p.ticker || !p.kline {
		t.Fatalf("missing feeds: %+v", p)
	}
}
