package market

import (
	"context"
	"encoding/json"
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
}

func (s *Service) Start(ctx context.Context) {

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
		var data interface{}
		if err := json.Unmarshal(event.Data, &data); err != nil {
			// Handle error
			continue
		}

		// TODO broadcast
		// broadcast(topic, data)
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
	price, _ := trade.Price.Float64()
	amount, _ := trade.Amount.Float64()
	turnover, _ := trade.Turnover.Float64()
	var ticker entity.Ticker
	if raw, err := s.redis.HGet(ctx, "ticker", trade.Symbol).Result(); err == nil && raw != "" {
		_ = json.Unmarshal([]byte(raw), &ticker)
	}
	// if not exist
	if ticker.Open.IsZero() {
		ticker.Open = trade.Price
		ticker.Symbol = trade.Symbol
		ticker.High = trade.Price
		ticker.Low = trade.Price
	}
	// update
	ticker.Close = trade.Price
	if trade.Price.GreaterThan(ticker.High) {
		ticker.High = trade.Price
	}
	if trade.Price.LessThan(ticker.Low) {
		ticker.Low = trade.Price
	}
	ticker.Volume = ticker.Volume.Add(trade.Amount)
	ticker.Turnover = ticker.Turnover.Add(trade.Turnover)
	ticker.Change = ticker.Close.Sub(ticker.Open)
	ticker.UpdateAt = trade.CreatedAt

	// save to redis
	if data, err := json.Marshal(ticker); err == nil {
		s.redis.HSet(ctx, "ticker", trade.Symbol, data)
	}

	return ticker
}

func (s *Service) publish(ctx context.Context, topic string, value interface{}) {

}
