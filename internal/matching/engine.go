package matching

import (
	"context"
	"fmt"
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/mq"
	"time"
)

type command struct {
	op    string // submit/cancel
	order *entity.Order
	res   chan *entity.Order
	done  chan struct{}
}
type Engine struct {
	book *OrderBook
	bus  *mq.Bus
	cmds chan command
}

func NewEngine(inst *entity.Instrument, bus *mq.Bus) *Engine {
	return &Engine{
		book: NewOrderBook(inst),
		bus:  bus,
		cmds: make(chan command, 1000),
	}
}

func (e *Engine) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case cmd := <-e.cmds:
			switch cmd.op {
			case "submit":
				trades, filled, cancelled := e.book.Submit(cmd.order)
				for _, order := range filled {
					order.Status = constant.OrderStatusFilled
					order.UpdatedAt = time.Now().UnixMilli()
				}
				for _, order := range cancelled {
					order.Status = constant.OrderStatusCancelled
					order.UpdatedAt = time.Now().UnixMilli()
				}
				e.publish(trades, filled)
				if len(cancelled) > 0 {
					e.publishJson(constant.TopicOrderUpdate, cancelled)
				}
				if cmd.done != nil {
					close(cmd.done)
				}

			case "cancel":
				cancelled := e.book.Cancel(cmd.order.OrderID)
				if cancelled != nil {
					cancelled.Status = constant.OrderStatusCancelled
					cancelled.UpdatedAt = time.Now().UnixMilli()
					e.publish(nil, nil)
					e.publishJson(constant.TopicOrderUpdate, cancelled)
				}
				cmd.res <- cancelled
			}
		}
	}
}

func (e *Engine) Submit(ctx context.Context, order *entity.Order) {
	done := make(chan struct{})
	select {
	case e.cmds <- command{
		op:    "submit",
		order: order,
		done:  done,
	}:
	case <-ctx.Done():
		return
	}
	select {
	case <-done:
	case <-ctx.Done():
		return
	}
}

func (e *Engine) Cancel(ctx context.Context, order *entity.Order) *entity.Order {
	res := make(chan *entity.Order, 1)
	select {
	case e.cmds <- command{
		op:    "cancel",
		order: order,
		res:   res,
	}:
	case <-ctx.Done():
		return nil
	}
	select {
	case cancelled := <-res:
		return cancelled
	case <-ctx.Done():
		return nil
	}
}

func (e *Engine) publish(trades []*entity.TradeEvent, filled []*entity.Order) {
	if len(trades) > 0 {
		e.publishJson(constant.TopicTrade, trades)
	}
	if len(filled) > 0 {
		e.publishJson(constant.TopicFillOrder, filled)
	}
	ask, bid := e.book.Plate(50)
	e.publishJson(constant.TopicPlate, ask)
	e.publishJson(constant.TopicPlate, bid)

}

func (e *Engine) publishJson(topic string, value interface{}) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := e.bus.Publish(ctx, topic, e.book.Inst.Symbol, value); err != nil {
		fmt.Println("publish err:", err)
	}
}
