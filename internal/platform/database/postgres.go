package database

import (
	"fmt"
	"my-go-exchange/internal/platform/config"

	"gorm.io/driver/postgres"

	"gorm.io/gorm"
)

func Open(cfg config.PostgresConfig) (*gorm.DB, error) {
	sslMode := "disable"
	if cfg.SSLMode {
		sslMode = "require"
	}
	dsn := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s", cfg.Host, cfg.Port, cfg.User, cfg.Password, cfg.Database, sslMode)
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, err
	}
	return db, nil
}
