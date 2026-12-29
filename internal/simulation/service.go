package simulation

import (
	"context"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
)

type Publisher interface {
	Publish(context.Context, string, string, interface{}) error
}

type Service struct{ Bus Publisher }

// Publish a coherent bid/ask snapshot. Only the best prices reach matching.
func (s Service) Depth(ctx context.Context, source string, seq int64, bid, ask entity.Plate) error {
	q := entity.Quote{Source: source, Seq: seq, Symbol: bid.Symbol, Timestamp: bid.Timestamp}
	if len(bid.Items) > 0 {
		q.BidPrice, q.BidAmount = bid.Items[0].Price, bid.Items[0].Amount
	}
	if len(ask.Items) > 0 {
		q.AskPrice, q.AskAmount = ask.Items[0].Price, ask.Items[0].Amount
	}
	ctx, cancel := context.WithTimeout(ctx, constant.FeedPublishTimeout)
	defer cancel()
	if err := s.Bus.Publish(ctx, constant.TopicQuote, q.Symbol, q); err != nil {
		return err
	}
	return s.Market(ctx, entity.ExternalMarket{Symbol: q.Symbol, Bid: &bid, Ask: &ask})
}

func (s Service) Market(ctx context.Context, data entity.ExternalMarket) error {
	ctx, cancel := context.WithTimeout(ctx, constant.FeedPublishTimeout)
	defer cancel()
	return s.Bus.Publish(ctx, constant.TopicExternalMarket, data.Symbol, data)
}
