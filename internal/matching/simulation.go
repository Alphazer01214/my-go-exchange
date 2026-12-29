package matching

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type executionPublisher interface {
	Publish(context.Context, string, string, interface{}) error
}

type quoteCommand struct {
	apply  func(context.Context) error
	result chan error
}

type pendingOrder struct {
	entity.Order
	seq int64
}

type QuoteEngine struct {
	inst        *entity.Instrument
	quote       *entity.Quote
	lastValid   *entity.Quote
	pending     map[string]*pendingOrder
	finished    map[string]struct{}
	earlyCancel map[string]int64
	liquidity   map[int64]usedLiquidity
	cmds        chan quoteCommand
	bus         executionPublisher
	done        chan struct{}
}

func NewQuoteEngine(inst *entity.Instrument, bus executionPublisher) *QuoteEngine {
	return &QuoteEngine{
		inst:        inst,
		bus:         bus,
		cmds:        make(chan quoteCommand, constant.QuoteQueueSize),
		done:        make(chan struct{}),
		pending:     make(map[string]*pendingOrder),
		finished:    make(map[string]struct{}),
		earlyCancel: make(map[string]int64),
		liquidity:   make(map[int64]usedLiquidity),
	}
}

// Run owns all mutable state for one instrument.
func (qe *QuoteEngine) Run(ctx context.Context) {
	defer close(qe.done)
	for {
		select {
		case <-ctx.Done():
			return
		case cmd := <-qe.cmds:
			cmd.result <- cmd.apply(ctx)
		}
	}
}

func (qe *QuoteEngine) dispatch(ctx context.Context, apply func(context.Context) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cmd := quoteCommand{apply, make(chan error, 1)}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-qe.done:
		return context.Canceled
	case qe.cmds <- cmd:
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-qe.done:
		return context.Canceled
	case err := <-cmd.result:
		return err
	}
}

func (qe *QuoteEngine) Submit(ctx context.Context, order *entity.Order) error {
	return qe.accept(ctx, order, 0, false)
}

// Rest resumes an open order after its committed fills have been counted.
func (qe *QuoteEngine) Rest(ctx context.Context, order *entity.Order, fills int64) error {
	return qe.accept(ctx, order, fills, true)
}

func (qe *QuoteEngine) accept(ctx context.Context, order *entity.Order, fills int64, restore bool) error {
	if order == nil || !order.IsSimulation || order.OrderID == "" || order.Symbol != qe.inst.Symbol ||
		order.InstrumentType != qe.inst.Type || qe.inst.Type != constant.InstrumentTypeSpot ||
		(order.Status != constant.OrderStatusNew && order.Status != constant.OrderStatusPartial) ||
		(order.OrderSide != constant.OrderSideBuy && order.OrderSide != constant.OrderSideSell) ||
		(order.OrderType != constant.OrderTypeLimit && order.OrderType != constant.OrderTypeMarket) ||
		(order.OrderType == constant.OrderTypeLimit && !order.Price.IsPositive()) ||
		(order.OrderSide == constant.OrderSideBuy && !order.QuoteAmount.IsPositive()) ||
		!order.RemainAmount.IsPositive() || fills < 0 {
		return errors.New("invalid simulation order")
	}
	p := &pendingOrder{*order, fills}
	return qe.dispatch(ctx, func(ctx context.Context) error {
		if _, ok := qe.finished[p.OrderID]; ok || qe.pending[p.OrderID] != nil {
			return nil
		}
		qe.pending[p.OrderID] = p
		member, early := qe.earlyCancel[p.OrderID]
		delete(qe.earlyCancel, p.OrderID)
		if early && member == p.MemberID {
			return qe.cancel(ctx, p)
		}
		if restore {
			// Never replay an IOC against a later quote.
			if p.OrderType == constant.OrderTypeMarket {
				return qe.cancel(ctx, p)
			}
			return nil
		}
		if err := qe.match(ctx, p); err != nil {
			return err
		}
		if p.OrderType == constant.OrderTypeMarket && p.RemainAmount.IsPositive() {
			return qe.cancel(ctx, p)
		}
		return nil
	})
}

func (qe *QuoteEngine) Cancel(ctx context.Context, order *entity.Order) error {
	if order == nil || !order.IsSimulation || order.OrderID == "" || order.Symbol != qe.inst.Symbol || order.InstrumentType != qe.inst.Type {
		return errors.New("invalid simulation cancel")
	}
	id, member := order.OrderID, order.MemberID
	return qe.dispatch(ctx, func(ctx context.Context) error {
		if _, ok := qe.finished[id]; ok {
			return nil
		}
		p := qe.pending[id]
		if p == nil {
			// Cancel and submit arrive on separate Kafka topics.
			qe.earlyCancel[id] = member
			return nil
		}
		if member != p.MemberID {
			return errors.New("simulation owner mismatch")
		}
		return qe.cancel(ctx, p)
	})
}

func (qe *QuoteEngine) cancel(ctx context.Context, p *pendingOrder) error {
	if err := qe.emit(ctx, p, constant.TopicSimulationEventCancel, decimal.Zero, p.RemainAmount); err != nil {
		return err
	}
	qe.finish(p)
	return nil
}

func (qe *QuoteEngine) finish(p *pendingOrder) {
	delete(qe.pending, p.OrderID)
	qe.finished[p.OrderID] = struct{}{}
}

// Retry the same event before accepting another command. A timeout may mean the
// broker already persisted the event, so the ID must survive retries.
func (qe *QuoteEngine) emit(ctx context.Context, p *pendingOrder, kind string, price, qty decimal.Decimal) error {
	ev := entity.SimulationEvent{
		TradeID:   uuid.NewString(),
		OrderID:   p.OrderID,
		Symbol:    p.Symbol,
		EventType: kind,
		OrderSeq:  p.seq + 1,
		Price:     price,
		Amount:    qty,
		Turnover:  price.Mul(qty).Round(constant.DecimalScale),
		Timestamp: time.Now().UnixMilli(),
	}
	if qe.quote != nil {
		ev.QuoteSeq = qe.quote.Seq
	}
	for {
		attempt, stop := context.WithTimeout(ctx, constant.PublishTimeout)
		err := qe.bus.Publish(attempt, constant.TopicSimulationExecution, p.OrderID, &ev)
		stop()
		if err == nil {
			p.seq++
			return nil
		}
		log.Printf("simulation execution %s/%d: %v", p.OrderID, ev.OrderSeq, err)
		select {
		case <-ctx.Done():
			return fmt.Errorf("publish execution: %w", ctx.Err())
		case <-time.After(constant.KafkaRetryDelay):
		}
	}
}
