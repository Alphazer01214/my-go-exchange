package social

import (
	"my-go-exchange/internal/platform/mq"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type Service struct{
	db *gorm.DB
	redis *redis.Client
	bus *mq.Bus
}
