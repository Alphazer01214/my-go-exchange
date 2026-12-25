package market

import (
	"context"
	"encoding/json"
	"fmt"
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/mq"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"gorm.io/gorm"
)

type Service struct {
	db    *gorm.DB
	cfg   *config.Config
	mongo *mongo.Database
	redis *redis.Client
	bus   *mq.Bus
	hub   *Hub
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
	go s.bus.Consume(ctx, "market", constant.TopicTrade, s.handleTrades)
	go s.bus.Consume(ctx, "market", constant.TopicPlate, s.handlePlate)
	go s.bus.Consume(ctx, "market", constant.TopicExternalMarket, s.handleExternalMarket)
	go s.bus.Consume(ctx, "market", constant.TopicPlaceOrder, s.handleOrderPlaced)
	go s.bus.Consume(ctx, "market", constant.TopicFillOrder, s.handleOrderCompleted)
	go s.bus.Consume(ctx, "market", constant.TopicSimulationOrder, s.handleOrderCompleted)
	go s.bus.Consume(ctx, "market", constant.TopicCancelOrder, s.handleOrderCancelled)
}

func (s *Service) subscribeEvents(ctx context.Context) {
	sub := s.redis.Subscribe(ctx, "market:event")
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
	if err := json.Unmarshal(data, &trades); err != nil {
		return err
	}
	for _, trade := range trades {
		s.processTrade(ctx, &trade)
	}
	return nil
}

func (s *Service) handlePlate(ctx context.Context, _, value interface{}) error {
	data := value.([]byte)
	var plate entity.Plate
	// items := make([]entity.PlateItem, 0)
	if err := json.Unmarshal(data, &plate); err != nil {
		return err
	}
	// set redis
	if err := s.redis.HSet(ctx, "market:plate"+plate.Symbol, plate.Side, data).Err(); err != nil {
		return err
	}
	ask, bid := s.getPlate(ctx, plate.Symbol)
	// broadcast to websocket
	s.publish(ctx, "plate:"+plate.Symbol, map[string]interface{}{
		"ask": ask,
		"bid": bid,
	})
	return nil
}

func (s *Service) handleOrderPlaced(ctx context.Context, _, value interface{}) error {
	var order entity.Order
	if err := json.Unmarshal(value.([]byte), &order); err != nil {
		return err
	}
	if order.IsSimulation && order.MemberID > 0 {
		s.publish(ctx, fmt.Sprintf("order:%d", order.MemberID), order)
	}
	return nil
}

func (s *Service) handleOrderCompleted(ctx context.Context, _, value interface{}) error {
	var orders []entity.Order
	data := value.([]byte)
	if err := json.Unmarshal(data, &orders); err != nil {
		return err
	}
	for i := range orders {
		s.publish(ctx, fmt.Sprintf("order:%v", orders[i].MemberID), orders[i])
	}
	return nil
}

func (s *Service) handleOrderCancelled(ctx context.Context, _, value interface{}) error {
	var order entity.Order
	data := value.([]byte)
	if err := json.Unmarshal(data, &order); err != nil {
		return err
	}
	if !order.IsSimulation {
		s.publish(ctx, fmt.Sprintf("order:%v", order.MemberID), order)
	}
	return nil
}

func (s *Service) processTrade(ctx context.Context, trade *entity.TradeEvent) {
	price, _ := trade.Price.Float64()
	amount, _ := trade.Amount.Float64()
	turnover, _ := trade.Turnover.Float64()

	// Mongo: trade collection
	tradeCol := s.mongo.Collection("trade_" + trade.Symbol)
	if _, err := tradeCol.InsertOne(ctx, bson.M{
		"trade_id":       trade.TradeID,
		"buy_order_id":   trade.BuyOrderID,
		"sell_order_id":  trade.SellOrderID,
		"maker_order_id": trade.MakerOrderID,
		"taker_order_id": trade.TakerOrderID,
		"price":          price,
		"amount":         amount,
		"turnover":       turnover,
		"timestamp":      trade.CreatedAt,
	}); err != nil {
		// Handle error
	}

	// Mongo: kline
	kline := s.updateKLine(ctx, trade)

	// Redis: ticker
	ticker := s.updateTicker(ctx, trade)

	// broadcast to websocket
	// broadcast only when trade event occurs
	s.publish(ctx, "trade:"+trade.Symbol, trade)
	s.publish(ctx, "kline:"+trade.Symbol+":1m", kline)
	s.publish(ctx, "ticker:"+trade.Symbol, ticker)
}

func (s *Service) updateKLine(ctx context.Context, trade *entity.TradeEvent) entity.KLine {
	price, _ := trade.Price.Float64()
	amount, _ := trade.Amount.Float64()
	turnover, _ := trade.Turnover.Float64()
	coll := s.mongo.Collection("kline_" + trade.Symbol + "_1m")
	// 假设 trade 的处理是短时间内的，用 trade event 的 create time 作为依据
	openTime := trade.CreatedAt / 60000 * 60000
	filter := bson.M{
		"symbol":  trade.Symbol,
		"period":  "1m",
		"open_at": openTime,
	}
	update := bson.M{
		"$setOnInsert": bson.M{
			"open": price,
		},
		"$set": bson.M{
			"close":   price,
			"symbol":  trade.Symbol,
			"period":  "1m",
			"open_at": openTime,
		},
		"$max": bson.M{
			"high": price,
		},
		"$min": bson.M{
			"low": price,
		},
		"$inc": bson.M{
			"volume":   amount,
			"turnover": turnover,
		},
	}
	_, err := coll.UpdateOne(ctx, filter, update, options.Update().SetUpsert(true))
	if err != nil {
		// Handle error
	}
	var kline entity.KLine
	err = coll.FindOne(ctx, filter).Decode(&kline)
	if err != nil {
		// Handle error
	}
	return kline
}

func (s *Service) updateTicker(ctx context.Context, trade *entity.TradeEvent) entity.Ticker {
	price := trade.Price.InexactFloat64()
	amount := trade.Amount.InexactFloat64()
	turnover := trade.Turnover.InexactFloat64()
	var ticker entity.Ticker
	if raw, err := s.redis.HGet(ctx, "ticker", trade.Symbol).Result(); err == nil && raw != "" {
		_ = json.Unmarshal([]byte(raw), &ticker)
	}
	// if not exist
	if ticker.Open == 0 {
		ticker.Open = price
		ticker.Symbol = trade.Symbol
		ticker.High = price
		ticker.Low = price
	}
	// update
	ticker.Close = price
	if price > ticker.High {
		ticker.High = price
	}
	if price < ticker.Low {
		ticker.Low = price
	}
	ticker.Volume += amount
	ticker.Turnover += turnover
	ticker.Change = ticker.Close - ticker.Open
	ticker.UpdateAt = trade.CreatedAt

	// save to redis
	if data, err := json.Marshal(ticker); err == nil {
		s.redis.HSet(ctx, "ticker", trade.Symbol, data)
	}

	return ticker
}

func (s *Service) getPlate(ctx context.Context, symbol string) (ask, bid entity.Plate) {
	ad := s.redis.HGet(ctx, "market:plate"+symbol, "ask").Val()
	bd := s.redis.HGet(ctx, "market:plate"+symbol, "bid").Val()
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
	s.redis.Publish(ctx, "market:event", payload)
}
