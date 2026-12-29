package matching

import (
	"container/list"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/position"

	"github.com/google/btree"
	"github.com/google/uuid"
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

	finished map[string]struct{}
	seq      int64
}

func NewOrderBook(inst *entity.Instrument) *OrderBook {
	return &OrderBook{
		Inst: inst,
		asks: btree.NewG[*level](constant.OrderBookDegree, func(a *level, b *level) bool {
			return a.price.LessThan(b.price)
		}),
		bids: btree.NewG[*level](constant.OrderBookDegree, func(a *level, b *level) bool {
			return a.price.GreaterThan(b.price)
		}),
		index:      make(map[string]*entry),
		finished:   make(map[string]struct{}),
		marketAsks: list.New(),
		marketBids: list.New(),
		seq:        0,
	}
}

func (ob *OrderBook) seen(id string) bool {
	_, done := ob.finished[id]
	return done || ob.index[id] != nil
}

func (ob *OrderBook) acceptable(o *entity.Order) bool {
	return o != nil && o.OrderID != "" && !ob.seen(o.OrderID) && !o.IsSimulation && o.CancelRemainAmount == nil &&
		o.Symbol == ob.Inst.Symbol && o.InstrumentType == ob.Inst.Type &&
		(o.Status == constant.OrderStatusNew || o.Status == constant.OrderStatusPartial) &&
		(o.OrderSide == constant.OrderSideBuy || o.OrderSide == constant.OrderSideSell) &&
		o.RemainAmount.IsPositive() && (o.OrderType == constant.OrderTypeLimit && o.Price.IsPositive() ||
		o.InstrumentType == constant.InstrumentTypePerpetual && o.OrderType == constant.OrderTypeLiquidation && position.IsReduce(o) && o.Price.IsPositive())
}

// Rest order, no matching
func (ob *OrderBook) Rest(order *entity.Order) {
	// 市价单不挂簿
	if order == nil || order.OrderType != constant.OrderTypeLimit {
		return
	}
	if !ob.acceptable(order) {
		return
	}
	ent := &entry{
		order: order,
	}
	ob.limit(ent)
}

// Submit order
// return trade events, filled orders and cancelled orders
func (ob *OrderBook) Submit(order *entity.Order) ([]*entity.TradeEvent, []*entity.Order, []*entity.Order) {
	if !ob.acceptable(order) {
		return nil, nil, nil
	}
	ent := &entry{
		order:  order,
		market: order.OrderType == constant.OrderTypeMarket,
	}
	var trades []*entity.TradeEvent
	var filled []*entity.Order
	var cancelled []*entity.Order
	var selfTrade bool
	trades, filled, selfTrade = ob.match(ent, trades, filled)

	if order.RemainAmount.IsPositive() {
		if ent.market || selfTrade || order.OrderType == constant.OrderTypeLiquidation {
			cancelled = append(cancelled, order)
		} else {
			ob.limit(ent)
		}
	} else {
		filled = append(filled, order)
	}
	for _, o := range filled {
		ob.finished[o.OrderID] = struct{}{}
	}
	for _, o := range cancelled {
		ob.finished[o.OrderID] = struct{}{}
	}
	return trades, filled, cancelled
}

func (ob *OrderBook) match(takerEnt *entry, trades []*entity.TradeEvent, filled []*entity.Order) ([]*entity.TradeEvent, []*entity.Order, bool) {
	var opposite *btree.BTreeG[*level] // opp
	taker := takerEnt.order
	if taker.OrderSide == constant.OrderSideBuy {
		opposite = ob.asks
	} else {
		opposite = ob.bids
	}

	for opposite.Len() > 0 && taker.RemainAmount.GreaterThan(decimal.Zero) {
		// lv: opposite level, contains orders with the same price
		lv, exist := opposite.Min()
		if !exist {
			break
		}
		if !takerEnt.market {
			if taker.OrderSide == constant.OrderSideBuy && lv.price.GreaterThan(taker.Price) {
				break
			}
			if taker.OrderSide == constant.OrderSideSell && lv.price.LessThan(taker.Price) {
				break
			}
		}

		// matching
		for lv.orders.Len() > 0 && taker.RemainAmount.GreaterThan(decimal.Zero) {
			makerElem := lv.orders.Front()
			makerEnt := lv.orders.Front().Value.(*entry)
			maker := makerEnt.order
			// if maker is filled then remove it
			if maker.RemainAmount.LessThanOrEqual(decimal.Zero) {
				// 1. remove from level's order list
				lv.orders.Remove(makerElem)
				// 2. remove from index
				delete(ob.index, maker.OrderID)
				// 3. add to filled
				filled = append(filled, maker)
				continue
			}
			if taker.RemainAmount.LessThanOrEqual(decimal.Zero) {
				break
			}
			// Cancel only the incoming remainder; earlier fills and FIFO are preserved.
			if ob.Inst.Type == constant.InstrumentTypePerpetual && taker.OrderSide == constant.OrderSideSell && !position.IsReduce(taker) && lv.price.GreaterThan(position.MaxExecution(taker)) {
				return trades, filled, true
			}
			if maker.MemberID == taker.MemberID {
				return trades, filled, true
			}
			amount := decimal.Min(taker.RemainAmount, maker.RemainAmount)
			trades = append(trades, ob.execute(takerEnt, makerEnt, lv.price, amount))
			if maker.RemainAmount.LessThanOrEqual(decimal.Zero) {
				lv.orders.Remove(makerElem)
				delete(ob.index, maker.OrderID)
				filled = append(filled, maker)
			}
		}
		if lv.orders.Len() == 0 {
			opposite.Delete(lv)
		}
	}
	return trades, filled, false
}

func (ob *OrderBook) execute(takerEnt *entry, makerEnt *entry, price decimal.Decimal, amount decimal.Decimal) *entity.TradeEvent {
	taker := takerEnt.order
	maker := makerEnt.order
	taker.RemainAmount = taker.RemainAmount.Sub(amount)
	maker.RemainAmount = maker.RemainAmount.Sub(amount)
	ob.seq++

	trades := &entity.TradeEvent{
		TradeID:      uuid.New().String(),
		Seq:          ob.seq,
		Price:        price,
		Amount:       amount,
		Symbol:       ob.Inst.Symbol,
		TakerOrderID: taker.OrderID,
		MakerOrderID: maker.OrderID,
		Turnover:     price.Mul(amount).Round(constant.DecimalScale),
		CreatedAt:    time.Now().UnixMilli(),
	}
	if taker.OrderSide == constant.OrderSideBuy {
		trades.BuyOrderID = taker.OrderID
		trades.SellOrderID = maker.OrderID
	} else {
		trades.BuyOrderID = maker.OrderID
		trades.SellOrderID = taker.OrderID
	}
	return trades
}

func (ob *OrderBook) Cancel(orderID string) *entity.Order {
	e, ok := ob.index[orderID]
	if !ok {
		return nil
	}
	ob.remove(e)
	ob.finished[orderID] = struct{}{}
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

func (ob *OrderBook) Plate(n int) (ask *entity.Plate, bid *entity.Plate) {
	return ob.askPlate(n), ob.bidPlate(n)
}

func (ob *OrderBook) askPlate(n int) *entity.Plate {
	tree := ob.asks
	plate := &entity.Plate{
		Symbol:    ob.Inst.Symbol,
		Side:      constant.PlateSideAsk,
		Items:     make([]entity.PlateItem, 0, n),
		Timestamp: time.Now().UnixMilli(),
	}
	tree.Ascend(func(lv *level) bool {
		if len(plate.Items) >= n {
			return false
		}
		amount := decimal.Zero
		for e := lv.orders.Front(); e != nil; e = e.Next() {
			ent := e.Value.(*entry)
			amount = amount.Add(ent.order.RemainAmount)
		}
		plate.Items = append(plate.Items, entity.PlateItem{
			Price:  lv.price,
			Amount: amount,
		})
		return true
	})
	return plate

}

func (ob *OrderBook) bidPlate(n int) *entity.Plate {
	tree := ob.bids
	plate := &entity.Plate{
		Symbol:    ob.Inst.Symbol,
		Side:      constant.PlateSideBid,
		Items:     make([]entity.PlateItem, 0, n),
		Timestamp: time.Now().UnixMilli(),
	}
	tree.Ascend(func(lv *level) bool {
		if len(plate.Items) >= n {
			return false
		}
		amount := decimal.Zero
		for e := lv.orders.Front(); e != nil; e = e.Next() {
			ent := e.Value.(*entry)
			amount = amount.Add(ent.order.RemainAmount)
		}
		plate.Items = append(plate.Items, entity.PlateItem{
			Price:  lv.price,
			Amount: amount,
		})
		return true
	})
	return plate
}
