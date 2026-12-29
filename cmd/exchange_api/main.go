package main

import (
	"context"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/exchange_api"
	"my-go-exchange/internal/platform/app"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/database"
	"my-go-exchange/internal/platform/mq"
)

func main() {
	cfg := config.Load(constant.ServiceExchangeAPI, constant.PortExchangeAPI)
	db, err := database.Open(cfg.PostgresConfig)
	if err != nil {
		panic(err)
	}
	bus := mq.NewBus(cfg.KafkaConfig.Brokers)
	defer bus.Close()
	svc := exchange_api.NewService(db, cfg, bus)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go svc.RunOutbox(ctx)
	router := app.NewRouter(cfg.Mode)
	exchange_api.NewApi(cfg, svc).RegisterRoutes(router)
	if err := app.Run(cfg, router); err != nil {
		panic(err)
	}
}
