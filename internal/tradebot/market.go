package tradebot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"github.com/gorilla/websocket"
	"github.com/shopspring/decimal"
)

type num = decimal.Decimal

var integer = decimal.NewFromInt

type depth struct{ Bid, Ask entity.Plate }

type mark struct {
	Price num   `json:"mark_price"`
	At    int64 `json:"mark_at"`
}

type quote struct {
	bid, ask, mid, previous num
	mark                    mark
	seen                    time.Time
	timestamp               int64
}

type market struct {
	entity.Instrument
	weight int
	anchor num
	sync.RWMutex
	q quote
}

func (m *market) snapshot() quote { m.RLock(); defer m.RUnlock(); return m.q }

func (m *market) update(d depth) {
	m.Lock()
	defer m.Unlock()
	q := &m.q
	ts := max(d.Bid.Timestamp, d.Ask.Timestamp)
	if ts < q.timestamp {
		return
	}
	q.timestamp = ts
	q.seen = time.Now()
	q.bid, q.ask = decimal.Zero, decimal.Zero
	if len(d.Bid.Items) > 0 {
		q.bid = d.Bid.Items[0].Price
	}
	if len(d.Ask.Items) > 0 {
		q.ask = d.Ask.Items[0].Price
	}
	mid := m.anchor
	if q.bid.IsPositive() && q.ask.GreaterThan(q.bid) {
		mid = q.ask.Add(q.bid).Div(integer(2))
	}
	if !mid.Equal(q.mid) {
		q.previous, q.mid = q.mid, mid
	}
}

func (m *market) setMark(v mark) {
	m.Lock()
	defer m.Unlock()
	if v.At > m.q.mark.At {
		m.q.mark = v
	}
}

func (m *market) reference(q quote) num {
	if time.Since(q.seen) > 3*time.Second {
		return decimal.Zero
	}
	if m.Type == "perpetual" {
		if time.Since(time.UnixMilli(q.mark.At)) > constant.QuoteMaxAge-400*time.Millisecond || q.mark.At > time.Now().Add(constant.QuoteClockSkew).UnixMilli() {
			return decimal.Zero
		}
		return q.mark.Price
	}
	if q.timestamp > 0 && time.Since(time.UnixMilli(q.timestamp)) > 3*time.Second {
		if q.bid.IsPositive() || q.ask.IsPositive() {
			return decimal.Zero
		}
		return m.anchor
	}
	return q.mid
}

func (b *bot) markets(ctx context.Context) ([]*market, error) {
	var ms []*market
	for _, cfg := range b.c.Markets {
		var items []struct {
			entity.Instrument
			Source string
			Sim    bool `json:"is_sim"`
		}
		if err := b.request(ctx, "", "/market/instruments?type="+url.QueryEscape(cfg.Type)+"&symbol="+url.QueryEscape(cfg.Symbol), nil, &items); err != nil {
			return nil, err
		}
		if len(items) != 1 || items[0].Source != "exchange" || items[0].Sim {
			return nil, fmt.Errorf("missing internal market %s; apply sql/init.sql", cfg.Symbol)
		}
		i := items[0].Instrument
		if cfg.Weight <= 0 || i.Symbol != cfg.Symbol || i.Type != cfg.Type || !i.PriceTick.IsPositive() || !i.AmountStep.IsPositive() || i.Type == "spot" && cfg.Anchor <= 0 || i.Type == "perpetual" && !i.MaxLeverage.IsPositive() {
			return nil, errors.New("invalid market configuration")
		}
		m := &market{Instrument: i, weight: cfg.Weight, anchor: integer(int64(cfg.Anchor))}
		ms = append(ms, m)
	}
	return ms, nil
}

func (b *bot) poll(ctx context.Context, ms []*market) {
	for _, m := range ms {
		sym := "?symbol=" + url.QueryEscape(m.Symbol)
		var d depth
		if err := b.request(ctx, "", "/market/plate"+sym, nil, &d); err == nil || status(err) == 404 {
			m.update(d)
		}
		if m.Type == "perpetual" {
			var v mark
			if b.request(ctx, "", "/market/mark"+sym, nil, &v) == nil {
				m.setMark(v)
			}
		}
	}
}

func (b *bot) stream(ctx context.Context, ms []*market) {
	topics := []string{}
	lookup := map[string]*market{}
	for _, m := range ms {
		lookup[m.Symbol] = m
		topics = append(topics, "plate:"+m.Symbol, "trade:"+m.Symbol)
		if m.Type == "perpetual" {
			topics = append(topics, "mark:"+m.Symbol)
		}
	}
	for ctx.Err() == nil {
		conn, _, err := websocket.DefaultDialer.DialContext(ctx, "ws"+strings.TrimPrefix(b.url("/market/ws"), "http"), nil)
		if err == nil {
			stop := context.AfterFunc(ctx, func() { conn.Close() })
			err = conn.WriteJSON(object{"op": "subscribe", "args": topics})
			for err == nil {
				var event entity.MarketEvent
				conn.SetReadDeadline(time.Now().Add(30 * time.Second))
				err = conn.ReadJSON(&event)
				kind, symbol, _ := strings.Cut(event.Topic, ":")
				m := lookup[symbol]
				if m == nil {
					continue
				}
				switch kind {
				case "plate":
					var d depth
					if json.Unmarshal(event.Data, &d) == nil {
						m.update(d)
					}
				case "mark":
					var v mark
					if json.Unmarshal(event.Data, &v) == nil {
						m.setMark(v)
					}
				case "trade":
					b.metrics.prints.Add(1)
				}
			}
			stop()
			conn.Close()
		}
		pause(ctx, time.Second)
	}
}
