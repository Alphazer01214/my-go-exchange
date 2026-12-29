package matching

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/mq"
	"my-go-exchange/internal/position"

	"gorm.io/gorm"
)

type Service struct {
	db  *gorm.DB
	cfg *config.Config
	bus *mq.Bus
	// Built before starting consumers; the maps are immutable after Start.
	engines map[string]*Engine
	sim     map[string]*QuoteEngine
}

func NewService(db *gorm.DB, cfg *config.Config, bus *mq.Bus) *Service {
	return &Service{db: db, cfg: cfg, bus: bus, engines: make(map[string]*Engine), sim: make(map[string]*QuoteEngine)}
}

func (s *Service) Start(ctx context.Context) error {
	var insts []entity.Instrument
	if err := s.db.WithContext(ctx).Find(&insts).Error; err != nil {
		return err
	}
	// A queued place is still owned by the outbox. Resting it here would lose
	// the first submit (and could leave a crossed book) when Kafka recovers.
	var orders []entity.Order
	if err := s.db.WithContext(ctx).Where("status IN ? AND cancel_remain_amount IS NULL", []string{constant.OrderStatusNew, constant.OrderStatusPartial}).
		Where("order_id NOT IN (?)", s.db.Table("exchange.order_outbox").Select("order_id").Where("topic=?", constant.TopicPlaceOrder)).
		Order("created_at, id").Find(&orders).Error; err != nil {
		return err
	}
	for _, inst := range insts {
		key := inst.Symbol + "|" + inst.Type
		if inst.Type == constant.InstrumentTypeSpot && s.cfg.SupportsSpot(inst.Symbol, true) {
			s.sim[key] = NewQuoteEngine(&inst, s.bus)
			go s.sim[key].Run(ctx)
		}
		if (inst.Type == constant.InstrumentTypePerpetual && s.cfg.Perpetual(inst.Symbol)) || (inst.Type == constant.InstrumentTypeSpot && s.cfg.SupportsSpot(inst.Symbol, false)) {
			s.engines[key] = NewEngine(&inst, s.bus)
		}
	}
	for i := range orders {
		o := &orders[i]
		key := o.Symbol + "|" + o.InstrumentType
		if o.IsSimulation {
			qe := s.sim[key]
			// Removed instruments can still be cancelled.
			if qe == nil {
				continue
			}
			var fills int64
			if o.Status == constant.OrderStatusPartial {
				if err := s.db.Model(&entity.TradeDetail{}).Where("order_id=?", o.OrderID).Count(&fills).Error; err != nil {
					return err
				}
			}
			if err := qe.Rest(ctx, o, fills); err != nil {
				return err
			}
			continue
		}
		if o.FeeRate == nil {
			log.Printf("legacy order %s requires reconciliation; not restored", o.OrderID)
			continue
		}
		if e := s.engines[key]; e != nil {
			if o.OrderType == constant.OrderTypeLiquidation {
				if err := e.apply(ctx, o, true); err != nil {
					return err
				}
				continue
			}
			e.book.Rest(o)
		}
	}
	for _, e := range s.engines {
		if e.book.Inst.Type == constant.InstrumentTypeSpot || s.cfg.Perpetual(e.book.Inst.Symbol) {
			ask, bid := e.book.Plate(constant.OrderBookDepth)
			if err := e.publish(ctx, constant.TopicPlate, ask); err != nil {
				return err
			}
			if err := e.publish(ctx, constant.TopicPlate, bid); err != nil {
				return err
			}
		}
		go e.Run(ctx)
	}
	go s.bus.Consume(ctx, constant.GroupMatching, constant.TopicPlaceOrder, s.consumeOrder)
	go s.bus.Consume(ctx, constant.GroupMatching, constant.TopicCancelOrder, s.consumeCancel)
	go s.bus.Consume(ctx, constant.GroupMatching, constant.TopicQuote, s.consumeQuote)
	return nil
}

func (s *Service) consumeOrder(ctx context.Context, _, value interface{}) error {
	return s.consumeCommand(ctx, value, false)
}

func (s *Service) consumeCancel(ctx context.Context, _, value interface{}) error {
	return s.consumeCommand(ctx, value, true)
}

func (s *Service) consumeCommand(ctx context.Context, value any, cancel bool) error {
	var msg entity.Order
	if err := json.Unmarshal(value.([]byte), &msg); err != nil {
		return err
	}
	// Never replay a stale command using its original quantity or owner.
	var o entity.Order
	res := s.db.WithContext(ctx).Where("order_id=? AND member_id=? AND symbol=? AND instrument_type=? AND is_simulation=?",
		msg.OrderID, msg.MemberID, msg.Symbol, msg.InstrumentType, msg.IsSimulation).Limit(1).Find(&o)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 || o.CancelRemainAmount != nil || (o.Status != constant.OrderStatusNew && o.Status != constant.OrderStatusPartial) {
		return nil
	}
	key := o.Symbol + "|" + o.InstrumentType
	if o.IsSimulation {
		qe := s.sim[key]
		if qe == nil {
			if !cancel {
				return nil
			}
			// A delisted simulation has no quote engine and cannot receive new fills.
			var fills int64
			if err := s.db.Model(&entity.TradeDetail{}).Where("order_id=?", o.OrderID).Count(&fills).Error; err != nil {
				return err
			}
			return s.bus.Publish(ctx, constant.TopicSimulationExecution, o.OrderID, &entity.SimulationEvent{
				TradeID: o.OrderID, OrderID: o.OrderID, Symbol: o.Symbol, EventType: constant.TopicSimulationEventCancel,
				OrderSeq: fills + 1, Amount: o.RemainAmount, Timestamp: time.Now().UnixMilli()})
		}
		if cancel {
			return qe.Cancel(ctx, &o)
		}
		return qe.Submit(ctx, &o)
	}
	if o.FeeRate == nil {
		log.Printf("legacy order %s requires reconciliation", o.OrderID)
		return nil
	}
	e := s.engines[key]
	if e == nil {
		if o.InstrumentType != constant.InstrumentTypeSpot && o.InstrumentType != constant.InstrumentTypePerpetual {
			return fmt.Errorf("no engine for %s", key)
		}
		if !cancel {
			return nil
		}
		// No book exists for a removed symbol. Only the owner can close its remainder.
		return s.bus.Publish(ctx, constant.TopicCancelOrderSuccess, o.Symbol, &entity.CancelOrderEvent{
			OrderID: o.OrderID, MemberID: o.MemberID, Symbol: o.Symbol, RemainAmount: o.RemainAmount, CancelledAt: time.Now().UnixMilli(), Reason: constant.CancelReasonDelisted})
	}
	if cancel {
		return e.Cancel(ctx, &o)
	}
	if o.InstrumentType == constant.InstrumentTypePerpetual {
		var inst entity.Instrument
		if err := s.db.WithContext(ctx).Where("symbol=?", o.Symbol).First(&inst).Error; err != nil {
			return err
		}
		if !position.Fresh(&inst, time.Now().UnixMilli()) {
			return e.Cancel(ctx, &o)
		}
	}
	return e.Submit(ctx, &o)
}

func (s *Service) consumeQuote(ctx context.Context, _, value interface{}) error {
	var quote entity.Quote
	if err := json.Unmarshal(value.([]byte), &quote); err != nil {
		return err
	}
	if qe := s.sim[quote.Symbol+"|"+constant.InstrumentTypeSpot]; qe != nil {
		return qe.UpdateQuote(ctx, &quote)
	}
	return nil
}
