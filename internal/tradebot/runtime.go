package tradebot

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
)

var errNoQuote = errors.New("waiting for fresh market data")

func (u *user) openOrders(ctx context.Context) error {
	var orders []entity.Order
	if err := u.call(ctx, "/exchange/order/open", nil, &orders); err != nil {
		return err
	}
	old := len(u.open)
	u.open = nil
	for _, o := range orders {
		if o.ClientID >= constant.TradebotClientBase && o.ClientID < constant.TradebotClientEnd && !o.IsSimulation && o.MemberID == u.s.Member.ID {
			u.open = append(u.open, o)
		}
	}
	u.b.metrics.outstanding.Add(int64(len(u.open) - old))
	for id, t := range u.pendingCancel {
		if time.Since(t) > 15*time.Second {
			delete(u.pendingCancel, id)
		}
	}
	return nil
}

func (u *user) syncOrders(ctx context.Context) error {
	if err := u.openOrders(ctx); err != nil {
		return err
	}
	if u.contract {
		var positions []entity.Position
		if err := u.call(ctx, "/exchange/positions", nil, &positions); err != nil {
			return err
		}
		u.positions = positions
	}
	u.nextSync = time.Now().Add(time.Duration(3000+u.rng.Intn(3000)) * time.Millisecond)
	return nil
}

func (u *user) funds(ctx context.Context) error {
	if u.spot {
		var r struct{ Accounts []entity.Account }
		if err := u.call(ctx, "/accounts?type=spot", nil, &r); err != nil {
			return err
		}
		u.balance = map[string]num{}
		for _, a := range r.Accounts {
			if a.Enable && !a.IsSimulation {
				u.balance[a.Asset] = a.Available
			}
		}
	}
	if u.contract {
		// Do not fan out a thousand risk queries while the shared mark is stale.
		fresh := false
		for _, m := range u.b.marketsLive {
			if m.Type == "perpetual" && m.reference(m.snapshot()).IsPositive() {
				fresh = true
				break
			}
		}
		if !fresh {
			u.free = integer(0)
			u.nextFunds = time.Now().Add(time.Second)
			return nil
		}
		var r struct {
			Free num `json:"available_to_open"`
		}
		if err := u.call(ctx, "/exchange/risk?asset=USDT", nil, &r); err != nil {
			if status(err) != 503 {
				return err
			}
		}
		u.free = r.Free
	}
	u.nextFunds = time.Now().Add(time.Duration(10+u.rng.Intn(10)) * time.Second)
	if u.contract && !u.free.IsPositive() {
		u.nextFunds = time.Now().Add(2 * time.Second)
	}
	return nil
}

func (u *user) cancel(ctx context.Context, o entity.Order) error {
	return u.call(ctx, "/exchange/order/cancel", object{"order_id": o.OrderID, "is_sim": false}, nil)
}

func (b *bot) cleanup(ctx context.Context) error {
	// Acknowledgement means queued. Verify completion through the member API.
	var remaining atomic.Int64
	for pass := 0; ; pass++ {
		remaining.Store(0)
		err := b.each(ctx, b.c.Workers, func(ctx context.Context, u *user) error {
			if err := u.openOrders(ctx); err != nil {
				return err
			}
			remaining.Add(int64(len(u.open)))
			if pass%5 == 0 {
				for _, o := range u.open {
					if err := u.cancel(ctx, o); err != nil && status(err) != 400 {
						return err
					}
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		log.Printf("cleanup open=%d", remaining.Load())
		if remaining.Load() == 0 {
			return nil
		}
		if err = pause(ctx, 2*time.Second); err != nil {
			return fmt.Errorf("outstanding orders %d: %w", remaining.Load(), err)
		}
	}
}

func (b *bot) inspect(ctx context.Context) error {
	var open, long, short, fills atomic.Int64
	err := b.each(ctx, b.c.Workers, func(ctx context.Context, u *user) error {
		u.contract = true
		if err := u.syncOrders(ctx); err != nil {
			return err
		}
		open.Add(int64(len(u.open)))
		for _, p := range u.positions {
			if !p.Amount.IsZero() {
				if p.PositionSide == "long" {
					long.Add(1)
				} else {
					short.Add(1)
				}
			}
		}
		var trades struct{ Total int64 }
		if err := u.call(ctx, "/exchange/trades?size=1", nil, &trades); err != nil {
			return err
		}
		fills.Add(trades.Total)
		return nil
	})
	log.Printf("open=%d long=%d short=%d cumulative_user_fills=%d", open.Load(), long.Load(), short.Load(), fills.Load())
	return err
}

func (b *bot) execute(parent context.Context, mode string, duration time.Duration) error {
	for _, u := range b.users {
		u.setup()
	}
	if mode == "status" {
		return b.inspect(parent)
	}
	if mode == "cancel" {
		return b.cleanup(parent)
	}
	ms, err := b.markets(parent)
	if err != nil {
		return err
	}
	if mode == "close-positions" {
		if err = b.cleanup(parent); err != nil {
			return err
		}
		b.poll(parent, ms)
		return b.closePositions(parent, ms)
	}
	b.marketsLive = ms
	b.poll(parent, ms)
	if err = b.each(parent, b.c.Workers, func(ctx context.Context, u *user) error {
		if err := u.syncOrders(ctx); err != nil {
			return err
		}
		return u.funds(ctx)
	}); err != nil {
		return err
	}
	b.poll(parent, ms)
	ctx, stop := context.WithCancel(parent)
	defer stop()
	if duration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, duration)
		defer cancel()
	}
	b.metrics = metrics{}
	for _, u := range b.users {
		b.metrics.outstanding.Add(int64(len(u.open)))
	}
	var wg sync.WaitGroup
	wg.Go(func() { b.stream(ctx, ms) })
	wg.Go(func() {
		for pause(ctx, time.Second) == nil {
			b.poll(ctx, ms)
		}
	})
	from := time.Now()
	wg.Go(func() {
		for pause(ctx, b.c.Report) == nil {
			b.metrics.report(from)
			from = time.Now()
		}
	})
	log.Printf("starting %d users ramp=%s", len(b.users), b.c.Ramp)
	for i, u := range b.users {
		wg.Go(func() {
			delay := b.c.Ramp * time.Duration(i) / time.Duration(len(b.users))
			if u.style.name == "maker" {
				delay /= 10
			}
			if pause(ctx, delay) != nil {
				return
			}
			b.metrics.active.Add(1)
			for ctx.Err() == nil {
				d := time.Duration(u.style.low+u.rng.Intn(u.style.high-u.style.low)) * time.Millisecond
				if u.style.name != "retail" {
					d /= time.Duration(b.speed)
				}
				if err := u.step(ctx, ms); err == errNoQuote {
					d = 500 * time.Millisecond
				} else if err != nil {
					u.nextSync = time.Time{}
					if status(err) >= 500 || status(err) == 0 {
						d += time.Second
					}
				}
				if u.contract && !u.contractPlaced || u.spot && !u.spotPlaced {
					d = 300 * time.Millisecond
				}
				// API acceptance can outrun matching. Give the order book time to drain.
				if u.participated && b.metrics.outstanding.Load() > int64(7*len(b.users)) {
					d *= 4
				}
				if b.metrics.slow.Load() {
					d *= 3
				}
				pause(ctx, d)
			}
		})
	}
	wg.Wait()
	b.metrics.report(from)
	clean, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return b.cleanup(clean)
}

func (b *bot) closePositions(ctx context.Context, ms []*market) error {
	var missed atomic.Int64
	err := b.each(ctx, b.c.Workers, func(ctx context.Context, u *user) error {
		u.contract = true
		if err := u.syncOrders(ctx); err != nil {
			return err
		}
		for _, p := range u.positions {
			if p.Amount.IsZero() {
				continue
			}
			for _, m := range ms {
				if m.Symbol != p.Symbol || m.Type != "perpetual" {
					continue
				}
				q := m.snapshot()
				buy := p.PositionSide == "short"
				price := q.bid
				if buy {
					price = q.ask
				}
				if !price.IsPositive() || !m.reference(q).IsPositive() {
					missed.Add(1)
					continue
				}
				if err := u.submit(ctx, m, buy, price, p.Amount.Abs(), p.PositionSide, p.MarginMode, p.Leverage); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if missed.Load() > 0 {
		return errors.New("some positions have no fresh executable quote; check status")
	}
	log.Print("close limit orders submitted; check status for remaining positions")
	return nil
}
