package matching

import (
	"context"
	"errors"
	"sort"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"github.com/shopspring/decimal"
)

type usedLiquidity struct{ bid, ask decimal.Decimal }

func (qe *QuoteEngine) UpdateQuote(ctx context.Context, quote *entity.Quote) error {
	if quote == nil || quote.Symbol != qe.inst.Symbol {
		return errors.New("invalid quote symbol")
	}
	q := *quote
	return qe.dispatch(ctx, func(ctx context.Context) error {
		prev := qe.quote
		if prev != nil && (q.Source != prev.Source || q.Seq <= prev.Seq) {
			return nil
		}
		qe.quote = &q
		if !qe.validQuote() {
			return nil
		}
		// Invalid updates suspend fills but must not replenish consumed size.
		if qe.lastValid != nil {
			qe.refreshLiquidity(qe.lastValid, &q)
		}
		qe.lastValid = &q
		orders := make([]*pendingOrder, 0, len(qe.pending))
		for _, p := range qe.pending {
			orders = append(orders, p)
		}
		sort.Slice(orders, func(i, j int) bool {
			a, b := orders[i], orders[j]
			if a.OrderSide != b.OrderSide {
				return a.OrderSide < b.OrderSide
			}
			if !a.Price.Equal(b.Price) {
				if a.OrderSide == constant.OrderSideBuy {
					return a.Price.GreaterThan(b.Price)
				}
				return a.Price.LessThan(b.Price)
			}
			if a.CreatedAt != b.CreatedAt {
				return a.CreatedAt < b.CreatedAt
			}
			return a.OrderID < b.OrderID
		})
		for _, p := range orders {
			if err := qe.match(ctx, p); err != nil {
				return err
			}
		}
		return nil
	})
}

// Amounts are absolute L1 sizes. An unchanged price/size never replenishes a
// consumed quote, even if deeper levels changed and advanced the feed sequence.
func (qe *QuoteEngine) refreshLiquidity(prev, next *entity.Quote) {
	askChanged := !prev.AskPrice.Equal(next.AskPrice)
	bidChanged := !prev.BidPrice.Equal(next.BidPrice)
	if !askChanged && !bidChanged && !next.AskAmount.LessThan(prev.AskAmount) && !next.BidAmount.LessThan(prev.BidAmount) {
		return
	}
	for id, u := range qe.liquidity {
		if askChanged {
			u.ask = decimal.Zero
		} else {
			u.ask = decimal.Min(u.ask, next.AskAmount)
		}
		if bidChanged {
			u.bid = decimal.Zero
		} else {
			u.bid = decimal.Min(u.bid, next.BidAmount)
		}
		if u.ask.IsZero() && u.bid.IsZero() {
			delete(qe.liquidity, id)
		} else {
			qe.liquidity[id] = u
		}
	}
}

func (qe *QuoteEngine) validQuote() bool {
	q := qe.quote
	if q == nil || q.Timestamp <= 0 || q.BidAmount.IsNegative() || q.AskAmount.IsNegative() ||
		q.BidPrice.IsNegative() || q.AskPrice.IsNegative() ||
		(q.AskPrice.IsPositive() && q.BidPrice.GreaterThan(q.AskPrice)) {
		return false
	}
	age := time.Since(time.UnixMilli(q.Timestamp))
	return age >= -constant.QuoteClockSkew && age <= constant.QuoteMaxAge
}

func (qe *QuoteEngine) match(ctx context.Context, p *pendingOrder) error {
	if !qe.validQuote() {
		return nil
	}
	q := qe.quote
	u := qe.liquidity[p.MemberID]
	buy := p.OrderSide == constant.OrderSideBuy
	price, size, used := q.BidPrice, q.BidAmount, &u.bid
	if buy {
		price, size, used = q.AskPrice, q.AskAmount, &u.ask
	}
	if !price.IsPositive() {
		return nil
	}
	if p.OrderType == constant.OrderTypeLimit &&
		((buy && price.GreaterThan(p.Price)) || (!buy && price.LessThan(p.Price))) {
		return nil
	}
	qty := decimal.Min(p.RemainAmount, size.Sub(*used))
	if buy {
		budget := p.QuoteAmount.Sub(p.Turnover)
		maxQty, _ := budget.QuoRem(price, constant.DecimalScale)
		qty = decimal.Min(qty, maxQty)
	}
	if step := qe.inst.AmountStep; step.IsPositive() {
		qty = qty.Sub(qty.Mod(step))
	}
	if !qty.IsPositive() {
		return nil
	}
	turnover := price.Mul(qty).Round(constant.DecimalScale)
	if !turnover.IsPositive() {
		return nil
	}
	if err := qe.emit(ctx, p, constant.TopicSimulationEventFill, price, qty); err != nil {
		return err
	}
	*used = used.Add(qty)
	qe.liquidity[p.MemberID] = u
	p.RemainAmount = p.RemainAmount.Sub(qty)
	p.Turnover = p.Turnover.Add(turnover)
	if p.RemainAmount.IsZero() {
		qe.finish(p)
	} else {
		p.Status = constant.OrderStatusPartial
	}
	return nil
}
