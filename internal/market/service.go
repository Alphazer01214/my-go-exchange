package market

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/mq"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/mongo"
	"gorm.io/gorm"
)

type Service struct {
	statsMu sync.Mutex
	db      *gorm.DB
	cfg     *config.Config
	mongo   *mongo.Database
	redis   *redis.Client
	bus     *mq.Bus
	hub     *Hub
}

func NewService(db *gorm.DB, cfg *config.Config, mongo *mongo.Database, redis *redis.Client, bus *mq.Bus, hub *Hub) *Service {
	return &Service{
		db:    db,
		cfg:   cfg,
		mongo: mongo,
		redis: redis,
		bus:   bus,
		hub:   hub,
	}
}

func (s *Service) Start(ctx context.Context) {
	go s.subscribeEvents(ctx)
	go s.refreshMarkets(ctx)
	go s.bus.Consume(ctx, constant.GroupMarket, constant.TopicTrade, s.handleTrades)
	go s.bus.Consume(ctx, constant.GroupMarket, constant.TopicPlate, s.handlePlate)
	go s.bus.Consume(ctx, constant.GroupMarket, constant.TopicExternalMarket, s.handleExternalMarket)
	go s.bus.Consume(ctx, constant.GroupMarket, constant.TopicPlaceOrder, s.handleOrderPlaced)
	go s.bus.Consume(ctx, constant.GroupMarket, constant.TopicFillOrder, s.handleOrderCompleted)
	go s.bus.Consume(ctx, constant.GroupMarket, constant.TopicSimulationOrder, s.handleOrderCompleted)
}

func (s *Service) subscribeEvents(ctx context.Context) {
	sub := s.redis.Subscribe(ctx, constant.MarketEventChannel)
	defer sub.Close()
	for msg := range sub.Channel() {
		var event entity.MarketEvent
		if err := json.Unmarshal([]byte(msg.Payload), &event); err != nil {
			// Handle error
			continue
		}
		s.hub.Broadcast(event.Topic, event.Data)
	}

}

func (s *Service) handleTrades(ctx context.Context, _, value interface{}) error {
	var trades []entity.TradeEvent
	data := value.([]byte)
	// Pre-migration engines wrote both individual and batched cancels to trade.
	if len(data) > 0 && data[0] == '{' {
		var old entity.Order
		if json.Unmarshal(data, &old) == nil && old.Status == constant.OrderStatusCancelled && old.OrderID != "" {
			return nil
		}
	}
	if err := json.Unmarshal(data, &trades); err != nil {
		return err
	}
	affected := make(map[string]map[int64]bool)
	for _, trade := range trades {
		if trade.TradeID == "" {
			continue
		}
		if !s.cfg.Internal(trade.Symbol) {
			continue
		}
		if err := s.processTrade(ctx, &trade); err != nil {
			return err
		}
		if affected[trade.Symbol] == nil {
			affected[trade.Symbol] = make(map[int64]bool)
		}
		affected[trade.Symbol][trade.CreatedAt/constant.MinuteMillis*constant.MinuteMillis] = true
	}
	for symbol, minutes := range affected {
		for start := range minutes {
			if err := s.updateKLine(ctx, symbol, start); err != nil {
				return err
			}
		}
		if _, err := s.updateTicker(ctx, symbol); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) handlePlate(ctx context.Context, _, value interface{}) error {
	data := value.([]byte)
	var plate entity.Plate

	if err := json.Unmarshal(data, &plate); err != nil {
		return err
	}
	if !s.cfg.Internal(plate.Symbol) || (plate.Side != constant.PlateSideBid && plate.Side != constant.PlateSideAsk) {
		return nil
	}
	var prev entity.Plate
	if raw, err := s.redis.HGet(ctx, constant.PlateKeyPrefix+plate.Symbol, plate.Side).Bytes(); err == nil && json.Unmarshal(raw, &prev) == nil && prev.Timestamp > plate.Timestamp {
		return nil
	}
	if err := s.redis.HSet(ctx, constant.PlateKeyPrefix+plate.Symbol, plate.Side, data).Err(); err != nil {
		return err
	}
	ask, bid := s.readPlateSides(ctx, plate.Symbol)
	// broadcast to websocket
	s.publish(ctx, constant.WSPlate+":"+plate.Symbol, map[string]interface{}{
		constant.PlateSideAsk: ask,
		constant.PlateSideBid: bid,
	})
	return nil
}

func (s *Service) handleOrderPlaced(ctx context.Context, _, value interface{}) error {
	var order entity.Order
	if err := json.Unmarshal(value.([]byte), &order); err != nil {
		return err
	}
	if order.InstrumentType != constant.InstrumentTypeSpot && order.InstrumentType != constant.InstrumentTypePerpetual {
		return nil
	}
	return s.publishOrder(ctx, order, true)
}

func (s *Service) handleOrderCompleted(ctx context.Context, _, value interface{}) error {
	var orders []entity.Order
	if err := json.Unmarshal(value.([]byte), &orders); err != nil {
		return err
	}
	for _, o := range orders {
		if err := s.publishOrder(ctx, o, false); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) publishOrder(ctx context.Context, o entity.Order, placed bool) error {
	if o.MemberID <= 0 {
		return nil
	}
	if !o.IsSimulation {
		// Place and fill are on different topics. Ignore late placement messages
		// and never expose an old engine's pre-commit terminal snapshot.
		var current entity.Order
		result := s.db.WithContext(ctx).Where("order_id=? AND member_id=? AND instrument_type=? AND NOT is_simulation", o.OrderID, o.MemberID, o.InstrumentType).Limit(1).Find(&current)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 || placed != (current.Status == constant.OrderStatusNew) {
			return nil
		}
		o = current
	}
	s.publish(ctx, fmt.Sprintf(constant.WSOrder+":%d", o.MemberID), o)
	return nil
}

func (s *Service) readPlateSides(ctx context.Context, symbol string) (ask, bid entity.Plate) {
	ad := s.redis.HGet(ctx, constant.PlateKeyPrefix+symbol, constant.PlateSideAsk).Val()
	bd := s.redis.HGet(ctx, constant.PlateKeyPrefix+symbol, constant.PlateSideBid).Val()
	if ad != "" {
		_ = json.Unmarshal([]byte(ad), &ask)
	}
	if bd != "" {
		_ = json.Unmarshal([]byte(bd), &bid)
	}
	return ask, bid
}

func (s *Service) publish(ctx context.Context, topic string, value interface{}) {
	data, ok := value.([]byte)
	if !ok {
		var err error
		data, err = json.Marshal(value)
		if err != nil {
			return
		}
	}
	payload, err := json.Marshal(entity.MarketEvent{
		Topic: topic,
		Data:  data,
	})
	if err != nil {
		// Handle error
		return
	}
	s.redis.Publish(ctx, constant.MarketEventChannel, payload)
}
