package matching

import (
	"container/list"
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"github.com/google/btree"
	"github.com/shopspring/decimal"
)

type level struct {
	price  decimal.Decimal
	orders *list.List
}
type entry struct {
	order  *entity.Order
	level  *level
	elem   *list.Element
	market bool
}

type OrderBook struct {
	//Symbol string
	Inst *entity.Instrument

	asks       *btree.BTreeG[*level]
	bids       *btree.BTreeG[*level]
	marketAsks *list.List
	marketBids *list.List
	index      map[string]*entry
}

func NewOrderBook(inst *entity.Instrument) *OrderBook {
	return &OrderBook{
		Inst: inst,
		asks: btree.NewG[*level](32, func(a *level, b *level) bool {
			return a.price.LessThan(b.price)
		}),
		bids: btree.NewG[*level](32, func(a *level, b *level) bool {
			return a.price.GreaterThan(b.price)
		}),
		index:      make(map[string]*entry),
		marketAsks: list.New(),
		marketBids: list.New(),
	}
}

// Submit order
// return trade events and filled orders
func (ob *OrderBook) Submit(order *entity.Order) ([]*entity.TradeEvent, []*entity.Order) {
	ent := &entry{
		order: order,
	}
	var trades []*entity.TradeEvent
	var filled []*entity.Order

}

func (ob *OrderBook) match(taker *entity.Order, trades []*entity.TradeEvent, filled []*entity.Order) ([]*entity.TradeEvent, []*entity.Order) {
	var opposite *btree.BTreeG[*level]  // opp
	if taker.OrderSide == constant.OrderSideBuy {
		opposite = ob.asks
	} else {
		opposite = ob.bids
	}

	for opposite.Len() > 0 && taker.RemainAmount.GreaterThanOrEqual(decimal.Zero) {
		lv :=
	}
}

func (ob *OrderBook) Cancel(orderID string) *entity.Order {
	e, ok := ob.index[orderID]
	if !ok {
		return nil
	}
	ob.remove(e)
	return e.order
}

func (ob *OrderBook) limit(e *entry) {
	order := e.order
	tree := ob.asks
	if order.OrderSide == constant.OrderSideBuy {
		tree = ob.bids
	}
	lv, ok := tree.Get(&level{
		price: order.Price,
	})
	// level not exist, create new level
	if !ok {
		lv = &level{
			price:  order.Price,
			orders: list.New(),
		}
		tree.ReplaceOrInsert(lv)
	}
	e.level = lv
	e.elem = lv.orders.PushBack(e)
	ob.index[order.OrderID] = e
}

func (ob *OrderBook) market(e *entry) {
	e.market = true
	if e.order.OrderSide == constant.OrderSideBuy {
		ob.marketBids.PushBack(e)
	} else {
		ob.marketAsks.PushBack(e)
	}
	ob.index[e.order.OrderID] = e
}

func (ob *OrderBook) remove(e *entry) {
	if e.market {
		if e.order.OrderSide == constant.OrderSideBuy {
			ob.marketBids.Remove(e.elem)
		} else {
			ob.marketAsks.Remove(e.elem)
		}
		delete(ob.index, e.order.OrderID)
		return
	}
	if e.level != nil {
		e.level.orders.Remove(e.elem)
		if e.level.orders.Len() == 0 {
			if e.order.OrderSide == constant.OrderSideBuy {
				ob.bids.Delete(e.level)
			} else {
				ob.asks.Delete(e.level)
			}
		}
	}
	delete(ob.index, e.order.OrderID)
}

func (ob *OrderBook) best(side string) *level {
	if side == constant.OrderSideBuy {

	}
}