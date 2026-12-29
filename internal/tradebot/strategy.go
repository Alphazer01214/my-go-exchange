package tradebot

import (
	"context"
	"math/rand"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"github.com/shopspring/decimal"
)

type style struct {
	name                               string
	end, low, high, aggressive, cancel int
}

var styles = []style{
	{"maker", 15, 200, 1000, 0, 30},
	{"scalper", 40, 200, 1500, 75, 25},
	{"retail", 65, 2000, 15000, 55, 10},
	{"trend", 77, 1000, 5000, 80, 15},
	{"reversion", 87, 1000, 4000, 60, 15},
	{"whale", 92, 3000, 20000, 75, 10},
	{"leveraged", 100, 500, 3000, 70, 20},
}

type state struct {
	rng                                      *rand.Rand
	style                                    style
	spot, contract                           bool
	leverage                                 num
	margin                                   string
	balance                                  map[string]num
	free                                     num
	open                                     []entity.Order
	positions                                []entity.Position
	nextSync, nextFunds                      time.Time
	lastID                                   int64
	participated, spotPlaced, contractPlaced bool
	pendingCancel                            map[string]time.Time
	round                                    int
}

func (u *user) setup() {
	u.pendingCancel = make(map[string]time.Time)
	u.rng = rand.New(rand.NewSource(u.b.c.Seed + int64(u.id)))
	// Both permutations are bijective over 100 users. The eight leveraged
	// slots map to market slots 44,51,...,93, all contract-enabled.
	mix := ((u.id-1)*37*13 + 3) % 100
	slot := mix * 43 % 100
	for _, s := range styles {
		if slot < s.end {
			u.style = s
			break
		}
	}
	u.spot = mix < 35 || mix >= 65
	u.contract = mix >= 35
	u.margin = "isolated"
	if u.rng.Intn(100) < 30 {
		u.margin = "cross"
	}
	x := u.rng.Intn(100)
	switch {
	case u.style.name == "leveraged":
		u.leverage = integer(50)
		if x < 50 {
			u.leverage = integer(100)
		}
	case x < 25:
		u.leverage = integer(1 + u.rng.Int63n(5))
	case x < 55:
		u.leverage = integer(10)
	case x < 80:
		u.leverage = integer(20)
	case x < 95:
		u.leverage = integer(50)
	default:
		u.leverage = integer(100)
	}
}

func (u *user) choose(ms []*market) *market {
	var picked *market
	total := 0
	for _, m := range ms {
		if m.Type == "spot" && !u.spot || m.Type == "perpetual" && (!u.contract || !m.reference(m.snapshot()).IsPositive()) {
			continue
		}
		// Try both markets early even for infrequent users.
		if u.spot && u.contract && u.spotPlaced != u.contractPlaced && ((m.Type == "spot" && !u.spotPlaced) || (m.Type == "perpetual" && !u.contractPlaced)) {
			return m
		}
		total += m.weight
		if u.rng.Intn(total) < m.weight {
			picked = m
		}
	}
	return picked
}

func (u *user) clientID() int64 {
	// Unique per member at microsecond resolution, below JavaScript's safe integer limit.
	u.lastID = max(u.lastID+1, constant.TradebotClientBase+time.Now().UnixMicro()%(constant.TradebotClientEnd-constant.TradebotClientBase))
	return u.lastID
}

func (u *user) decision(m *market, q quote, ref num) (bool, bool, num) {
	r := u.rng
	s := u.style
	buy := r.Intn(100) < 45+u.id%11
	aggressive := r.Intn(100) < s.aggressive
	scale := int64(1 + r.Intn(20))
	switch s.name {
	case "maker":
		buy = (u.round+u.id)%2 == 0
		scale *= 3
	case "trend":
		if q.previous.IsPositive() && !q.mid.Equal(q.previous) {
			buy = q.mid.GreaterThan(q.previous)
		}
	case "reversion":
		anchor := m.anchor
		if m.Type == "perpetual" {
			anchor = q.mark.Price
		}
		if !q.mid.Equal(anchor) {
			buy = q.mid.LessThan(anchor)
		}
	case "whale":
		scale *= 25
	case "retail":
		scale = 1 + r.Int63n(4)
	}
	if m.Type == "spot" && u.balance[m.BaseAsset].Mul(ref).GreaterThan(u.balance[m.QuoteAsset].Mul(integer(2))) {
		buy = false
	}
	return buy, aggressive, integer(scale).Mul(integer(250)).Div(ref)
}

func priceFor(m *market, q quote, ref num, buy, cross bool, ticks int64) num {
	tick := m.PriceTick
	if buy {
		ticks = -ticks
	}
	p := ref.Add(tick.Mul(integer(ticks)))
	if cross {
		target := q.bid
		if buy {
			target = q.ask
		}
		if target.IsPositive() && target.Sub(ref).Abs().LessThanOrEqual(ref.Mul(decimal.New(3, -3))) {
			p = target.Sub(tick.Mul(integer(ticks / 2)))
		} else {
			p = ref.Sub(tick.Mul(integer(ticks)))
		}
	}
	return p.Div(tick).Round(0).Mul(tick)
}

func (u *user) submit(ctx context.Context, m *market, buy bool, price, qty num, side, margin string, lev num) error {
	if !price.IsPositive() {
		return nil
	}
	if m.MaxVolume.IsPositive() {
		qty = decimal.Min(qty, m.MaxVolume)
	}
	if m.Type == "spot" {
		if buy {
			qty = decimal.Min(qty, u.balance[m.QuoteAsset].Div(price))
		} else {
			qty = decimal.Min(qty, u.balance[m.BaseAsset])
		}
	}
	qty = qty.Sub(qty.Mod(m.AmountStep))
	if !qty.IsPositive() || qty.LessThan(m.MinVolume) {
		return nil
	}
	dir := "sell"
	if buy {
		dir = "buy"
	}
	in := object{"order_type": "limit", "is_sim": false, "client_id": u.clientID(), "symbol": m.Symbol, "order_side": dir, "price": price.String()}
	if m.Type == "perpetual" {
		in["position_side"] = side
		in["position_margin_mode"] = margin
		in["leverage"] = lev.String()
		in["amount_unit"] = "base"
	} else if buy {
		qty = qty.Mul(price)
	}
	in["amount"] = qty.String()
	var o entity.Order
	if err := u.call(ctx, "/exchange/order/place/"+m.Type, in, &o); err != nil {
		return err
	}
	if m.Type == "spot" {
		u.spotPlaced = true
	} else {
		u.contractPlaced = true
	}
	if !u.participated {
		u.participated = true
		u.b.metrics.participants.Add(1)
	}
	if o.OrderID != "" && (o.Status == "new" || o.Status == "partial") {
		u.open = append([]entity.Order{o}, u.open...)
		u.b.metrics.outstanding.Add(1)
	}
	return nil
}

func (u *user) step(ctx context.Context, ms []*market) error {
	m := u.choose(ms)
	if !u.contractPlaced && m != nil && m.Type == "perpetual" && !u.free.IsPositive() {
		u.nextFunds = time.Time{}
	}
	if m == nil && len(u.open) == 0 {
		return errNoQuote
	}
	if time.Now().After(u.nextSync) || len(u.open) >= u.b.c.MaxOpen {
		if err := u.syncOrders(ctx); err != nil {
			return err
		}
	}
	if time.Now().After(u.nextFunds) {
		if err := u.funds(ctx); err != nil {
			return err
		}
	}
	if len(u.open) > 0 {
		o := u.open[len(u.open)-1]
		if len(u.open) >= u.b.c.MaxOpen || time.Since(time.UnixMilli(o.CreatedAt)) > 30*time.Second || u.rng.Intn(100) < u.style.cancel {
			// Fills are asynchronous. Refresh before trying to cancel a cached order.
			if err := u.openOrders(ctx); err != nil {
				return err
			}
			if len(u.open) > 0 {
				u.nextSync = time.Now().Add(time.Second)
				for i := len(u.open) - 1; i >= 0; i-- {
					o := u.open[i]
					if time.Since(u.pendingCancel[o.OrderID]) > 15*time.Second {
						if err := u.cancel(ctx, o); err != nil {
							return err
						}
						u.pendingCancel[o.OrderID] = time.Now()
						return nil
					}
				}
				if len(u.open) >= u.b.c.MaxOpen {
					return nil
				}
			}
		}
	}
	if m == nil {
		return errNoQuote
	}
	q := m.snapshot()
	ref := m.reference(q)
	if !ref.IsPositive() {
		return nil
	}
	u.round++
	buy, cross, qty := u.decision(m, q, ref)
	side, margin, lev := "", u.margin, decimal.Min(u.leverage, m.MaxLeverage)
	if m.Type == "perpetual" {
		side = "short"
		if buy {
			side = "long"
		}
		reduce := false
		for _, p := range u.positions {
			if p.Symbol != m.Symbol || p.Amount.IsZero() {
				continue
			}
			pnl := ref.Sub(p.EntryPrice).Mul(p.Amount)
			exit := p.Margin.IsPositive() && pnl.Abs().GreaterThan(p.Margin.Mul(decimal.New(5, -2)))
			if exit || u.rng.Intn(100) < 45 {
				reduce = true
				side = p.PositionSide
				buy = side == "short"
				cross = true
				lev = p.Leverage
				margin = p.MarginMode
				qty = p.Amount.Abs()
				if !exit && u.rng.Intn(2) == 0 {
					qty = qty.Div(integer(2))
				}
				break
			}
		}
		if reduce {
			// A stale position may already have been reduced by a previous fill.
			if err := u.syncOrders(ctx); err != nil {
				return err
			}
			remaining := integer(0)
			for _, p := range u.positions {
				if p.Symbol == m.Symbol && p.PositionSide == side {
					remaining = p.Amount.Abs()
				}
			}
			qty = decimal.Min(qty, remaining)
			if qty.IsZero() {
				return nil
			}
			u.nextSync = time.Time{}
		}
		if !reduce && u.free.LessThan(qty.Mul(ref).Div(lev)) {
			return nil
		}
		for _, o := range u.open {
			if o.Symbol == m.Symbol && o.PositionSide == side {
				if reduce || o.OrderSide == "buy" && side == "short" || o.OrderSide == "sell" && side == "long" {
					return nil
				}
				lev = o.Leverage
				margin = o.PositionMarginMode
			}
		}
		for _, p := range u.positions {
			if p.Symbol == m.Symbol && p.PositionSide == side && !p.Amount.IsZero() {
				lev = p.Leverage
				margin = p.MarginMode
			}
		}
	}
	price := priceFor(m, q, ref, buy, cross, 1+u.rng.Int63n(9))
	return u.submit(ctx, m, buy, price, qty, side, margin, lev)
}
