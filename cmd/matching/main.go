package main

import (
	"context"
	"my-go-exchange/internal/matching"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/database"
	"my-go-exchange/internal/platform/mq"
)

func main() {
	cfg := config.Load("../config/config.yaml")
	bus := mq.NewBus(cfg.KafkaConfig.Brokers)
	defer bus.Close()
	db, err := database.Open(cfg.PostgresConfig)
	if err != nil {
		panic(err)
	}
	s := matching.NewService(db, cfg, bus)
	s.Start(context.Background())
}