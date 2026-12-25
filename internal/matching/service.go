package matching

import (
	"context"
	"encoding/json"
	"fmt"
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/mq"
	"sync"
	"time"

	"gorm.io/gorm"
)

type Service struct {
	db  *gorm.DB
	cfg *config.Config
	bus *mq.Bus

	mu      sync.Mutex
	assets  map[string]*entity.Asset      // symbol -> asset
	insts   map[string]*entity.Instrument // symbol -> instrument
	engines map[string]*Engine            // symbol -> engine
	sim     map[string]*QuoteEngine       // symbol -> quote engine
}

func NewService(db *gorm.DB, cfg *config.Config, bus *mq.Bus) *Service {
	return &Service{
		db:      db,
		cfg:     cfg,
		bus:     bus,
		assets:  make(map[string]*entity.Asset),
		insts:   make(map[string]*entity.Instrument),
		engines: make(map[string]*Engine),
		sim:     make(map[string]*QuoteEngine),
	}
}

func (s *Service) Start(ctx context.Context) error {
	var assets []entity.Asset
	var insts []entity.Instrument
	if err := s.db.Find(&insts).Error; err != nil {
		return err
	}
	if err := s.db.Find(&assets).Error; err != nil {
		return err
	}

	s.mu.Lock()
	// start engines
	for _, inst := range insts {
		s.insts[inst.Symbol] = &inst
		key := inst.Symbol + "|" + inst.Type
		s.engines[key] = NewEngine(&inst, s.bus)
		if inst.Type == constant.InstrumentTypeSpot {
			s.sim[key] = NewQuoteEngine(&inst, s.bus)
			go s.sim[key].Run(ctx)
		}

		go s.engines[key].Run(ctx)
	}
	s.mu.Unlock()

	// rebuild orders
	var orders []entity.Order
	if err := s.db.Where("status = ? or status = ?", constant.OrderStatusNew, constant.OrderStatusPartial).Order("created_at asc").Find(&orders).Error; err != nil {
		return err
	}

	for idx := range orders {
		order := &orders[idx]
		if order.IsSimulation {
			qe := s.getQuoteEngine(order.Symbol + "|" + order.InstrumentType)
			if qe == nil {
				return fmt.Errorf("no simulation engine for %s/%s", order.Symbol, order.InstrumentType)
			}
			var fills int64
			if order.Status == constant.OrderStatusPartial {
				if err := s.db.Model(&entity.TradeDetail{}).Where("order_id = ?", order.OrderID).Count(&fills).Error; err != nil {
					return err
				}
			}
			if err := qe.Rest(ctx, order, fills); err != nil {
				return err
			}
			continue
		}
		if engine := s.getEngine(order.Symbol + "|" + order.InstrumentType); engine != nil {
			engine.book.Rest(order)
		}
	}
	// init finished, start consuming
	go s.bus.Consume(ctx, "matching", constant.TopicPlaceOrder, s.consumeOrder)
	go s.bus.Consume(ctx, "matching", constant.TopicCancelOrder, s.consumeCancel)
	go s.bus.Consume(ctx, "matching", constant.TopicQuote, s.consumeQuote)

	return nil
}

func (s *Service) consumeOrder(ctx context.Context, _, value interface{}) error {
	data := value.([]byte)
	var order entity.Order
	if err := json.Unmarshal(data, &order); err != nil {
		return err
	}
	if order.IsSimulation {
		quote := s.getQuoteEngine(order.Symbol + "|" + order.InstrumentType)
		if quote == nil {
			return fmt.Errorf("no simulation engine for %s/%s", order.Symbol, order.InstrumentType)
		}
		return quote.Submit(ctx, &order)
	} else {
		engine := s.getEngine(order.Symbol + "|" + order.InstrumentType)
		if engine == nil {
			return nil
		}
		engine.Submit(ctx, &order)
	}

	return nil

}
func (s *Service) consumeCancel(ctx context.Context, _, value interface{}) error {
	var order entity.Order
	data := value.([]byte)
	if err := json.Unmarshal(data, &order); err != nil {
		return err
	}
	if order.IsSimulation {
		quote := s.getQuoteEngine(order.Symbol + "|" + order.InstrumentType)
		if quote == nil {
			return fmt.Errorf("no simulation engine for %s/%s", order.Symbol, order.InstrumentType)
		}
		return quote.Cancel(ctx, &order)
	}
	engine := s.getEngine(order.Symbol + "|" + order.InstrumentType)
	if engine == nil {
		return nil
	}
	// engine.Cancel(ctx, &order)
	// 出现撤单先于挂单
	for i := 0; i < 10; i++ {
		if cancelled := engine.Cancel(ctx, &order); cancelled != nil {
			return nil
		}

		select {
		case <-ctx.Done():
			return nil
		case <-time.After(50 * time.Millisecond):
		}
	}

	return nil
}

func (s *Service) consumeQuote(ctx context.Context, _ interface{}, value interface{}) error {
	var quote entity.Quote
	if err := json.Unmarshal(value.([]byte), &quote); err != nil {
		return err
	}
	if qe := s.getQuoteEngine(quote.Symbol + "|" + constant.InstrumentTypeSpot); qe != nil {
		return qe.UpdateQuote(ctx, &quote)
	}
	return nil
}

func (s *Service) getEngine(symbol string) *Engine {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.engines[symbol]
}

func (s *Service) getQuoteEngine(symbol string) *QuoteEngine {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sim[symbol]
}
