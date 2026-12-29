package market

import (
	"context"
	"encoding/json"
	"errors"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// A public print never enters the settlement topic. Binance's KLine and Ticker
// are cumulative snapshots, so replaying prints must not increment them.
func (s *Service) handleExternalMarket(ctx context.Context, _, value interface{}) error {
	var m entity.ExternalMarket
	if err := json.Unmarshal(value.([]byte), &m); err != nil {
		return err
	}
	symbol := m.Symbol
	if symbol == "" {
		return errors.New("missing market symbol")
	}
	if !s.cfg.SupportsSpot(symbol, true) {
		return nil
	}
	if m.Bid != nil || m.Ask != nil {
		if m.Bid == nil || m.Ask == nil || m.Bid.Symbol != symbol || m.Ask.Symbol != symbol {
			return errors.New("inconsistent external depth")
		}
		bid, err := json.Marshal(m.Bid)
		if err != nil {
			return err
		}
		ask, err := json.Marshal(m.Ask)
		if err != nil {
			return err
		}
		if err := s.redis.HSet(ctx, constant.PlateKeyPrefix+symbol, constant.PlateSideBid, bid, constant.PlateSideAsk, ask).Err(); err != nil {
			return err
		}
		s.publish(ctx, constant.WSPlate+":"+symbol, map[string]*entity.Plate{constant.PlateSideBid: m.Bid, constant.PlateSideAsk: m.Ask})
	}
	if m.Ticker != nil {
		if m.Ticker.Symbol != symbol {
			return errors.New("inconsistent external ticker")
		}
		raw, err := json.Marshal(m.Ticker)
		if err != nil {
			return err
		}
		if err := s.redis.HSet(ctx, constant.TickerKey, symbol, raw).Err(); err != nil {
			return err
		}
		s.publish(ctx, constant.WSTicker+":"+symbol, raw)
	}
	if k := m.KLine; k != nil {
		if k.Symbol != symbol {
			return errors.New("inconsistent external candle")
		}
		doc := bson.M{"symbol": symbol, "period": constant.KlinePeriod1m, "open_at": k.OpenAt,
			"open": k.Open.InexactFloat64(), "close": k.Close.InexactFloat64(), "high": k.High.InexactFloat64(), "low": k.Low.InexactFloat64(),
			"volume": k.Volume.InexactFloat64(), "turnover": k.Turnover.InexactFloat64()}
		_, err := s.mongo.Collection(constant.KlineCollectionPrefix+symbol+constant.KlineCollectionSuffix).UpdateOne(ctx, bson.M{"_id": k.OpenAt}, bson.M{"$set": doc}, options.Update().SetUpsert(true))
		if err != nil {
			return err
		}
		s.publish(ctx, constant.WSKline+":"+symbol+constant.WSKlineSuffix, k)
	}
	if len(m.Trades) > 0 {
		writes := make([]mongo.WriteModel, 0, len(m.Trades))
		for _, t := range m.Trades {
			if t.Symbol != symbol || t.TradeID == "" {
				return errors.New("inconsistent external trade")
			}
			doc := bson.M{"trade_id": t.TradeID, "symbol": symbol, "timestamp": t.CreatedAt, "price": t.Price.InexactFloat64(), "amount": t.Amount.InexactFloat64(), "turnover": t.Turnover.InexactFloat64()}
			writes = append(writes, mongo.NewUpdateOneModel().SetFilter(bson.M{"_id": t.TradeID}).SetUpdate(bson.M{"$setOnInsert": doc}).SetUpsert(true))
		}
		_, err := s.mongo.Collection(constant.TradeCollectionPrefix+symbol).BulkWrite(ctx, writes, options.BulkWrite().SetOrdered(false))
		if err != nil {
			return err
		}
		for i := range m.Trades {
			s.publish(ctx, constant.WSTrade+":"+symbol, &m.Trades[i])
		}
	}
	return nil
}
