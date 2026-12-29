package main

import (
	"context"
	"os"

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
	if os.Getenv("EXCHANGE_LOCAL_LOW_LATENCY") == "1" {
		// Keep a bounded, warm pool during the local load test.
		pool, err := db.DB()
		if err != nil {
			panic(err)
		}
		pool.SetMaxOpenConns(24)
		pool.SetMaxIdleConns(24)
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
