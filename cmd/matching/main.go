package main

import (
	"context"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/matching"
	"my-go-exchange/internal/platform/app"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/database"
	"my-go-exchange/internal/platform/mq"
)

func main() {
	cfg := config.Load(constant.ServiceMatching, constant.PortMatching)
	db, err := database.Open(cfg.PostgresConfig)
	if err != nil {
		panic(err)
	}
	bus := mq.NewBus(cfg.KafkaConfig.Brokers)
	defer bus.Close()
	ctx := context.Background()
	svc := matching.NewService(db, cfg, bus)
	if err := svc.Start(ctx); err != nil {
		panic(err)
	}

	if err := app.Run(cfg, app.NewRouter(cfg.Mode)); err != nil {
		panic(err)
	}
}
