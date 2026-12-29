package market

import (
	"context"
	"encoding/json"
	"errors"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var ErrSnapshotUnavailable = errors.New("market snapshot unavailable")

func (s *Service) ListInstruments(ctx context.Context, kind, symbol string) ([]InstrumentResp, error) {
	q := s.db.WithContext(ctx).Where("type = ? AND enable AND enable_exchange", kind)
	if symbol != "" {
		q = q.Where("symbol = ?", symbol)
	}
	var items []entity.Instrument
	if err := q.Order("symbol").Find(&items).Error; err != nil {
		return nil, err
	}
	result := make([]InstrumentResp, 0, len(items))
	for _, i := range items {
		item := InstrumentResp{Instrument: i, Source: constant.MarketSourceExchange}
		if kind == constant.InstrumentTypePerpetual {
			if !s.cfg.Perpetual(i.Symbol) {
				continue
			}
			item.IndexSymbol = s.cfg.Exchange.Indexes[i.Symbol]
		} else if s.cfg.SupportsSpot(i.Symbol, true) {
			item.IsSim = true
			item.Source = constant.MarketSourceBinance
		} else if !s.cfg.SupportsSpot(i.Symbol, false) {
			continue
		}
		result = append(result, item)
	}

	return result, nil
}

func (s *Service) GetMark(ctx context.Context, symbol string) (MarkResp, error) {
	var inst entity.Instrument
	if err := s.db.WithContext(ctx).Where("symbol = ? AND type = ?", symbol, constant.InstrumentTypePerpetual).First(&inst).Error; err != nil {
		return MarkResp{}, err
	}
	if inst.MarkAt == 0 {
		return MarkResp{}, ErrSnapshotUnavailable
	}
	return markSnapshot(&inst, s.cfg.Exchange.Indexes[symbol]), nil
}

func (s *Service) GetTicker(ctx context.Context, symbol string) ([]byte, error) {
	raw, err := s.redis.HGet(ctx, constant.TickerKey, symbol).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, ErrSnapshotUnavailable
	}
	return raw, err
}

func (s *Service) GetPlate(ctx context.Context, symbol string) (PlateResp, error) {
	data, err := s.redis.HMGet(ctx, constant.PlateKeyPrefix+symbol, constant.PlateSideBid, constant.PlateSideAsk).Result()
	if err != nil {
		return PlateResp{}, err
	}
	if data[0] == nil || data[1] == nil {
		return PlateResp{}, ErrSnapshotUnavailable
	}
	return PlateResp{Bid: json.RawMessage(data[0].(string)), Ask: json.RawMessage(data[1].(string))}, nil
}

func (s *Service) ListTrades(ctx context.Context, symbol string, limit int) ([]bson.M, error) {
	return s.history(ctx, constant.TradeCollectionPrefix+symbol, "timestamp", limit)
}

func (s *Service) ListKLines(ctx context.Context, symbol string, limit int) ([]bson.M, error) {
	return s.history(ctx, constant.KlineCollectionPrefix+symbol+constant.KlineCollectionSuffix, "open_at", limit)
}

func (s *Service) history(ctx context.Context, collection, field string, limit int) ([]bson.M, error) {
	sort := bson.D{{Key: field, Value: -1}, {Key: "seq", Value: -1}, {Key: "_id", Value: -1}}
	projection := bson.M{"_id": 0, "maker_order_id": 0, "taker_order_id": 0, "sell_order_id": 0, "buy_order_id": 0}
	opts := options.Find().SetSort(sort).SetLimit(int64(limit)).SetProjection(projection)
	cursor, err := s.mongo.Collection(collection).Find(ctx, bson.M{}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	docs := []bson.M{}
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, err
	}
	return docs, nil
}
