package binance

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/shopspring/decimal"
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/matching"
	"my-go-exchange/internal/simulation"
)

type recorder struct {
	quotes []entity.Quote
	public []entity.ExternalMarket
	fills  []entity.SimulationEvent
}

func (r *recorder) Publish(_ context.Context, topic, key string, value interface{}) error {
	switch topic {
	case constant.TopicQuote:
		r.quotes = append(r.quotes, value.(entity.Quote))
	case constant.TopicExternalMarket:
		r.public = append(r.public, value.(entity.ExternalMarket))
	case constant.TopicSimulationExecution:
		r.fills = append(r.fills, *value.(*entity.SimulationEvent))
	default:
		panic("unexpected topic: " + topic)
	}
	return nil
}

func TestCombinedStreamToMatching(t *testing.T) {
	const book = `{"stream":"btcusdt@depth20@100ms","data":{"lastUpdateId":45,"bids":[["100.01","5"],["99.99","1"]],"asks":[["100.02","2"],["100.03","10"]]}}`
	const trade = `{"stream":"btcusdt@trade","data":{"s":"BTCUSDT","t":123,"T":300000,"p":"100.015","q":"0.1"}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/stream" || r.URL.Query().Get("streams") != "btcusdt@depth20@100ms/btcusdt@trade/btcusdt@ticker/btcusdt@kline_1m" {
			t.Error(r.URL)
			w.WriteHeader(400)
			return
		}
		up := websocket.Upgrader{}
		ws, err := up.Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer ws.Close()
		for _, msg := range []string{book, book, strings.Replace(book, "45", "44", 1), trade, trade,
			`{"stream":"btcusdt@ticker","data":{"s":"BTCUSDT","E":300000,"o":"98","c":"100","h":"101","l":"97","v":"5","q":"500","O":1,"C":300000}}`,
			`{"stream":"btcusdt@kline_1m","data":{"s":"BTCUSDT","k":{"i":"1m","t":300000,"T":359999,"o":"98","c":"100","h":"101","l":"97","v":"5","q":"500"}}}`} {
			if err := ws.WriteMessage(websocket.TextMessage, []byte(msg)); err != nil {
				t.Error(err)
				return
			}
		}
		ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(time.Second))
	}))
	defer server.Close()
	events := &recorder{}
	c := New("ws"+strings.TrimPrefix(server.URL, "http"), simulation.Service{Bus: events})
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := c.Subscribe(ctx, []string{"BTC/USDT"}); err != nil {
		t.Fatal(err)
	}
	var seq, id int64
	for range 2 {
		err := c.stream(ctx, "btcusdt", c.symbols["btcusdt"], &seq, &id)
		if !websocket.IsCloseError(err, websocket.CloseNormalClosure) {
			t.Fatal(err)
		}
	}
	if len(events.quotes) != 1 || seq != 45 || id != 123 {
		t.Fatal(events)
	}
	var levels, prints int
	var ticker, kline bool
	for _, m := range events.public {
		if m.Bid != nil {
			levels += len(m.Bid.Items) + len(m.Ask.Items)
		}
		prints += len(m.Trades)
		if len(m.Trades) > 0 && m.Trades[0].Turnover.String() != "10.0015" {
			t.Fatal(m)
		}
		if m.Ticker != nil {
			ticker = m.Ticker.Open == 98 && m.Ticker.Close == 100
		}
		if m.KLine != nil {
			kline = m.KLine.OpenAt == 300000
		}
	}
	if levels != 4 || prints != 1 || !ticker || !kline {
		t.Fatal(events.public)
	}
	qe := matching.NewQuoteEngine(&entity.Instrument{Symbol: "BTC/USDT", Type: "spot"}, events)
	go qe.Run(ctx)
	if err := qe.UpdateQuote(ctx, &events.quotes[0]); err != nil {
		t.Fatal(err)
	}
	for _, side := range []string{"buy", "sell"} {
		o := entity.Order{Symbol: "BTC/USDT", InstrumentType: "spot", OrderID: side, MemberID: 1, IsSimulation: true, OrderSide: side, OrderType: "limit", Status: "new", RemainAmount: decimal.NewFromInt(4), QuoteAmount: decimal.NewFromInt(500), Price: decimal.NewFromInt(101)}
		if side == "sell" {
			o.Price = decimal.NewFromInt(99)
		}
		if err := qe.Submit(ctx, &o); err != nil {
			t.Fatal(err)
		}
	}
	if len(events.fills) != 2 || events.fills[0].Price.String() != "100.02" || events.fills[0].Amount.String() != "2" || events.fills[1].Price.String() != "100.01" {
		t.Fatal(events.fills)
	}
}

func TestRejectInvalidDepth(t *testing.T) {
	for _, data := range []string{
		`{"lastUpdateId":2,"asks":[]}`,
		`{"lastUpdateId":2,"asks":[["10"]],"bids":[]}`,
		`{"lastUpdateId":2,"asks":[["10","1"]],"bids":[["11","1"]]}`,
		`{"lastUpdateId":2,"asks":[],"bids":[["10","1"],["11","1"]]}`,
	} {
		if _, _, _, err := parseDepth("BTC/USDT", packet{Data: json.RawMessage(data)}); err == nil {
			t.Fatal(data)
		}
	}
}
