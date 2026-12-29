package tradebot

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"github.com/shopspring/decimal"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func testUser(t *testing.T, handler func(*http.Request) string) *user {
	b := &bot{c: config{Host: "127.0.0.1"}, pool: make(chan struct{}, 1)}
	b.orders.rate = 1000
	b.requests.rate = 2000
	b.http = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "Bearer sample" || r.URL.Query().Get("is_sim") != "false" {
			t.Fatal("missing identity or environment")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(handler(r)))}, nil
	})}
	u := &user{b: b, id: 1, s: session{Token: "sample", Renew: time.Now().Add(time.Hour)}}
	u.s.Member.ID = 9
	u.setup()
	return u
}

func TestAPIOrderUnits(t *testing.T) {
	var calls int
	u := testUser(t, func(r *http.Request) string {
		var in object
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			t.Fatal(err)
		}
		if r.URL.Port() != "6003" || r.Method != "POST" || in["is_sim"] != false || in["client_id"].(float64) < float64(constant.TradebotClientBase) {
			t.Fatal(in)
		}
		want := []string{"6000", "2", "2"}[calls]
		if in["amount"] != want {
			t.Fatal(in)
		}
		if calls == 2 && (in["position_side"] != "short" || in["amount_unit"] != "base" || in["leverage"] != "20" || !strings.HasSuffix(r.URL.Path, "/perpetual")) {
			t.Fatal(in)
		}
		calls++
		return `{"code":0,"data":{"order_id":"one","status":"new"}}`
	})
	u.balance = map[string]num{"ETH": integer(3), "USDT": integer(6000)}
	m := &market{Instrument: entity.Instrument{Type: "spot", Symbol: "ETH/USDT", BaseAsset: "ETH", QuoteAsset: "USDT", AmountStep: decimal.New(1, -4)}}
	for i := range 3 {
		if i == 2 {
			m.Type = "perpetual"
			m.Symbol = "ETHUSDT"
		}
		if err := u.submit(t.Context(), m, i == 0, integer(3000), integer(2), "short", "cross", integer(20)); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 3 {
		t.Fatal(calls)
	}
}

func TestOnlyOwnedOrders(t *testing.T) {
	u := testUser(t, func(r *http.Request) string {
		if r.URL.Path == "/api/v1/accounts" {
			if r.URL.Port() != "6002" {
				t.Fatal(r.URL)
			}
			return `{"data":{"accounts":[]}}`
		}
		return `{"data":[{"member_id":9,"client_id":12},{"member_id":8,"client_id":8000000000000001},{"member_id":9,"client_id":8000000000000002,"is_simulation":true},{"member_id":9,"client_id":8000000000000003,"order_id":"own"}]}`
	})
	if err := u.openOrders(t.Context()); err != nil || len(u.open) != 1 || u.open[0].OrderID != "own" {
		t.Fatal(err, u.open)
	}
	if err := u.funds(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestUserDistribution(t *testing.T) {
	var spot, contract int
	counts := map[string]int{}
	for i := 1; i <= 1000; i++ {
		u := user{id: i, b: &bot{}}
		u.setup()
		if u.spot {
			spot++
		}
		if u.contract {
			contract++
		}
		if u.style.name == "leveraged" && !u.contract {
			t.Fatal("leveraged user missing contract")
		}
		counts[u.style.name]++
		a, b := u.clientID(), u.clientID()
		if a >= b || b >= constant.TradebotClientEnd {
			t.Fatal(a, b)
		}
	}
	if spot != 700 || contract != 650 || len(counts) != 7 || counts["maker"] != 150 {
		t.Fatal(spot, contract, counts)
	}
}

func TestMarkExpiry(t *testing.T) {
	m := market{Instrument: entity.Instrument{Type: "perpetual"}}
	m.update(depth{})
	m.setMark(mark{integer(100), time.Now().Add(-time.Minute).UnixMilli()})
	if m.reference(m.snapshot()).IsPositive() {
		t.Fatal("stale mark")
	}
	m.setMark(mark{integer(101), time.Now().UnixMilli()})
	m.setMark(mark{integer(102), 1})
	if !m.reference(m.snapshot()).Equal(integer(101)) {
		t.Fatal("mark regressed")
	}
}

func TestOrderAcknowledgementAtShutdown(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	u := testUser(t, func(r *http.Request) string {
		stop()
		if r.Context().Err() != nil {
			t.Error("interrupted an in-flight order")
		}
		return `{"code":0,"data":{"order_id":"committed"}}`
	})
	if err := u.call(ctx, "/exchange/order/place/spot", object{}, nil); err != nil {
		t.Fatal(err)
	}
	if u.b.metrics.counts["accepted"] != 1 {
		t.Fatal("lost acknowledgement")
	}
	if err := u.call(ctx, "/exchange/order/place/spot", object{}, nil); err == nil {
		t.Fatal("new order after shutdown")
	}
}
