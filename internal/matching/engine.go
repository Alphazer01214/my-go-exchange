package matching

import (
	"context"
	"errors"
	"log"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
)

type command struct {
	order  entity.Order
	cancel bool
	result chan error
}

type Engine struct {
	book *OrderBook
	bus  executionPublisher
	cmds chan command
	done chan struct{}
}

func NewEngine(inst *entity.Instrument, bus executionPublisher) *Engine {
	return &Engine{book: NewOrderBook(inst), bus: bus, cmds: make(chan command, constant.MatchQueueSize), done: make(chan struct{})}
}

func (e *Engine) Run(ctx context.Context) {
	defer close(e.done)
	for {
		select {
		case <-ctx.Done():
			return
		case cmd := <-e.cmds:
			cmd.result <- e.apply(ctx, &cmd.order, cmd.cancel)
		}
	}
}

func (e *Engine) Submit(ctx context.Context, o *entity.Order) error { return e.dispatch(ctx, o, false) }
func (e *Engine) Cancel(ctx context.Context, o *entity.Order) error { return e.dispatch(ctx, o, true) }

func (e *Engine) dispatch(ctx context.Context, o *entity.Order, cancel bool) error {
	if o == nil {
		return errors.New("missing order")
	}
	cmd := command{order: *o, cancel: cancel, result: make(chan error, 1)}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-e.done:
		return context.Canceled
	case e.cmds <- cmd:
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-e.done:
		return context.Canceled
	case err := <-cmd.result:
		return err
	}
}

func (e *Engine) apply(ctx context.Context, o *entity.Order, cancel bool) error {
	if _, done := e.book.finished[o.OrderID]; done {
		return nil
	}
	if cancel {
		if current := e.book.index[o.OrderID]; current != nil {
			if current.order.MemberID != o.MemberID {
				return errors.New("cancel owner mismatch")
			}
			o = e.book.Cancel(o.OrderID)
		} else {
			// The service re-read the active order from PostgreSQL. If the cancel
			// overtook place, close it here and suppress the later submit.
			if !e.book.acceptable(o) {
				return nil
			}
			e.book.finished[o.OrderID] = struct{}{}
		}
		if err := e.confirm(ctx, o, constant.CancelReasonUser); err != nil {
			return err
		}
	} else {
		if e.book.seen(o.OrderID) {
			return nil
		}
		if !e.book.acceptable(o) {
			return errors.New("invalid order for book")
		}
		trades, _, cancelled := e.book.Submit(o)
		// Keep large sweeps below the Kafka writer's per-message byte limit.
		for len(trades) > 0 {
			n := min(len(trades), constant.TradeBatchSize)
			if err := e.publish(ctx, constant.TopicTrade, trades[:n]); err != nil {
				return err
			}
			trades = trades[n:]
		}
		// Settlement publishes both spot and contract snapshots after commit.
		for _, order := range cancelled {
			reason := constant.CancelReasonSelfTrade
			if order.OrderType == constant.OrderTypeLiquidation {
				reason = constant.CancelReasonLiquidationIOC
			} else if order.InstrumentType == constant.InstrumentTypePerpetual {
				reason = constant.CancelReasonRiskOrSelfTrade
			}
			if err := e.confirm(ctx, order, reason); err != nil {
				return err
			}
		}
	}
	ask, bid := e.book.Plate(constant.OrderBookDepth)
	if err := e.publish(ctx, constant.TopicPlate, ask); err != nil {
		return err
	}
	return e.publish(ctx, constant.TopicPlate, bid)
}

func (e *Engine) confirm(ctx context.Context, o *entity.Order, reason string) error {
	ev := entity.CancelOrderEvent{OrderID: o.OrderID, MemberID: o.MemberID, Symbol: o.Symbol, RemainAmount: o.RemainAmount,
		CancelledAt: time.Now().UnixMilli(), Reason: reason}
	return e.publish(ctx, constant.TopicCancelOrderSuccess, &ev)
}

// Keep ownership of the command and its original IDs until Kafka acknowledges.
func (e *Engine) publish(ctx context.Context, topic string, value any) error {
	for {
		attempt, cancel := context.WithTimeout(ctx, constant.PublishTimeout)
		err := e.bus.Publish(attempt, topic, e.book.Inst.Symbol, value)
		cancel()
		if err == nil {
			return nil
		}
		log.Printf("matching %s %s: %v", e.book.Inst.Symbol, topic, err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(constant.KafkaRetryDelay):
		}
	}
}
