package account

import (
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/mq"

	"gorm.io/gorm"
)

type Service struct {
	db  *gorm.DB
	cfg *config.Config
	bus *mq.Bus
}

func NewService(db *gorm.DB, cfg *config.Config, bus *mq.Bus) *Service {
	return &Service{
		db:  db,
		cfg: cfg,
		bus: bus,
	}
}
