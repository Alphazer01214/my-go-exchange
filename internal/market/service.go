package market

import (
	"context"
	"encoding/json"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/mq"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/mongo"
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

}
