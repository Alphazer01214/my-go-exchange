package market

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/position"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Only public fields go to market history and WebSocket subscribers.
func (s *Service) processTrade(ctx context.Context, t *entity.TradeEvent) error {
	if t.CreatedAt <= 0 || !t.Price.IsPositive() || !t.Amount.IsPositive() || !t.Price.Mul(t.Amount).Round(constant.DecimalScale).Equal(t.Turnover) {
		return fmt.Errorf("invalid print %s", t.TradeID)
	}
	doc := bson.M{"trade_id": t.TradeID, "symbol": t.Symbol, "price": t.Price.InexactFloat64(), "amount": t.Amount.InexactFloat64(),
		"turnover": t.Turnover.InexactFloat64(), "timestamp": t.CreatedAt, "seq": t.Seq}
	col := s.mongo.Collection(constant.TradeCollectionPrefix + t.Symbol)
	doc["_id"] = t.TradeID
	result, err := col.UpdateOne(ctx, bson.M{"trade_id": t.TradeID}, bson.M{"$setOnInsert": doc}, options.Update().SetUpsert(true))
	if err != nil {
		return err
	}
	if result.UpsertedCount > 0 {
		delete(doc, "_id")
		doc["created_at"] = t.CreatedAt
		s.publish(ctx, constant.WSTrade+":"+t.Symbol, doc)
	}
	return nil
}

type candle struct {
	Open     float64 `bson:"open" json:"open"`
	High     float64 `bson:"high" json:"high"`
	Low      float64 `bson:"low" json:"low"`
	Close    float64 `bson:"close" json:"close"`
	Volume   float64 `bson:"volume" json:"volume"`
	Turnover float64 `bson:"turnover" json:"turnover"`
}

// Rebuild a bounded event-time window from deduplicated prints. A retry after
// inserting a print but before materializing its candle repairs the snapshot.
func (s *Service) aggregate(ctx context.Context, symbol string, start, end int64) (*candle, error) {
	col := s.mongo.Collection(constant.TradeCollectionPrefix + symbol)
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"timestamp": bson.M{"$gte": start, "$lt": end}}}},
		{{Key: "$sort", Value: bson.D{{Key: "timestamp", Value: 1}, {Key: "seq", Value: 1}, {Key: "_id", Value: 1}}}},
		{{Key: "$group", Value: bson.M{"_id": nil, "open": bson.M{"$first": "$price"}, "close": bson.M{"$last": "$price"},
			"low": bson.M{"$min": "$price"}, "high": bson.M{"$max": "$price"}, "volume": bson.M{"$sum": "$amount"}, "turnover": bson.M{"$sum": "$turnover"}}}},
	}
	cur, err := col.Aggregate(ctx, pipeline, options.Aggregate().SetAllowDiskUse(true))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	if !cur.Next(ctx) {
		return nil, cur.Err()
	}
	var bar candle
	if err := cur.Decode(&bar); err != nil {
		return nil, err
	}
	return &bar, nil
}

func (s *Service) updateKLine(ctx context.Context, symbol string, start int64) error {
	bar, err := s.aggregate(ctx, symbol, start, start+constant.MinuteMillis)
	if err != nil || bar == nil {
		return err
	}
	doc := bson.M{"symbol": symbol, "period": constant.KlinePeriod1m, "open_at": start, "open": bar.Open, "high": bar.High, "low": bar.Low,
		"close": bar.Close, "volume": bar.Volume, "turnover": bar.Turnover}
	_, err = s.mongo.Collection(constant.KlineCollectionPrefix+symbol+constant.KlineCollectionSuffix).UpdateOne(ctx, bson.M{"open_at": start}, bson.M{"$set": doc}, options.Update().SetUpsert(true))
	if err != nil {
		return err
	}
	s.publish(ctx, constant.WSKline+":"+symbol+constant.WSKlineSuffix, doc)
	return nil
}

// Only the two edge minutes need individual prints; at most 1439 closed
// candles are read regardless of the number of trades in the last 24 hours.
func (s *Service) rollingWindow(ctx context.Context, symbol string, now int64) (*candle, error) {
	start := now - constant.TickerWindowMillis
	first := (start/constant.MinuteMillis + 1) * constant.MinuteMillis
	last := now / constant.MinuteMillis * constant.MinuteMillis
	bar, err := s.aggregate(ctx, symbol, start+1, first)
	if err != nil {
		return nil, err
	}
	appendBar := func(next candle) {
		if bar == nil {
			bar = &next
			return
		}
		bar.High = math.Max(bar.High, next.High)
		bar.Low = math.Min(bar.Low, next.Low)
		bar.Close = next.Close
		bar.Volume += next.Volume
		bar.Turnover += next.Turnover
	}
	cur, err := s.mongo.Collection(constant.KlineCollectionPrefix+symbol+constant.KlineCollectionSuffix).Find(ctx, bson.M{"open_at": bson.M{"$gte": first, "$lt": last}}, options.Find().SetSort(bson.D{{Key: "open_at", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var next candle
		if err := cur.Decode(&next); err != nil {
			return nil, err
		}
		appendBar(next)
	}
	if err := cur.Err(); err != nil {
		return nil, err
	}
	tail, err := s.aggregate(ctx, symbol, last, now+1)
	if err != nil {
		return nil, err
	}
	if tail != nil {
		appendBar(*tail)
	}
	return bar, nil
}

func (s *Service) updateTicker(ctx context.Context, symbol string) (*entity.Ticker, error) {
	s.statsMu.Lock()
	defer s.statsMu.Unlock()
	now := time.Now().UnixMilli()
	bar, err := s.rollingWindow(ctx, symbol, now)
	if err != nil {
		return nil, err
	}
	if bar == nil {
		removed, err := s.redis.HDel(ctx, constant.TickerKey, symbol).Result()
		if removed > 0 {
			s.publish(ctx, constant.WSTicker+":"+symbol, bson.M{"symbol": symbol, "update_at": now, "empty": true})
		}
		return nil, err
	}
	tick := &entity.Ticker{Symbol: symbol, Open: bar.Open, High: bar.High, Low: bar.Low, Close: bar.Close, Volume: bar.Volume, Turnover: bar.Turnover, Change: bar.Close - bar.Open, UpdateAt: now}
	raw, err := json.Marshal(tick)
	if err != nil {
		return nil, err
	}
	if err := s.redis.HSet(ctx, constant.TickerKey, symbol, raw).Err(); err != nil {
		return nil, err
	}
	s.publish(ctx, constant.WSTicker+":"+symbol, raw)
	return tick, nil
}

func markSnapshot(inst *entity.Instrument, source string) MarkResp {
	return MarkResp{
		Symbol:          inst.Symbol,
		IndexSymbol:     source,
		MarkPrice:       inst.MarkPrice,
		MarkAt:          inst.MarkAt,
		Stale:           !position.Fresh(inst, time.Now().UnixMilli()),
		FundingFeeRate:  inst.FundingFeeRate,
		FundingInterval: inst.FundingInterval,
		LastFundingAt:   inst.LastFundingAt,
		NextFundingAt:   inst.LastFundingAt + int64(inst.FundingInterval)*time.Second.Milliseconds(),
	}
}

func (s *Service) refreshMarkets(ctx context.Context) {
	for _, symbol := range s.cfg.Exchange.Symbols {
		col := s.mongo.Collection(constant.TradeCollectionPrefix + symbol)
		if _, err := col.Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "trade_id", Value: 1}}, Options: options.Index().SetUnique(true)}); err != nil {
			log.Printf("check duplicate trades for %s: %v", symbol, err)
		}
		if _, err := s.mongo.Collection(constant.KlineCollectionPrefix+symbol+constant.KlineCollectionSuffix).Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "open_at", Value: 1}}, Options: options.Index().SetUnique(true)}); err != nil {
			log.Printf("check duplicate candles for %s: %v", symbol, err)
		}
		if _, err := col.Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "timestamp", Value: 1}, {Key: "seq", Value: 1}, {Key: "_id", Value: 1}}}); err != nil {
			log.Printf("trade index %s: %v", symbol, err)
		}
	}
	timer := time.NewTicker(constant.MarketRefreshInterval)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-timer.C:
			for symbol, source := range s.cfg.Exchange.Indexes {
				var inst entity.Instrument
				if err := s.db.WithContext(ctx).Where("symbol=? AND type=?", symbol, constant.InstrumentTypePerpetual).First(&inst).Error; err == nil {
					s.publish(ctx, constant.WSMark+":"+symbol, markSnapshot(&inst, source))
				}
			}
			// The 24h window also moves during quiet markets.
			if now.Unix()%constant.TickerRefreshSeconds == 0 {
				for _, symbol := range s.cfg.Exchange.Symbols {
					if _, err := s.updateTicker(ctx, symbol); err != nil {
						log.Printf("ticker %s: %v", symbol, err)
					}
				}
			}
		}
	}
}
