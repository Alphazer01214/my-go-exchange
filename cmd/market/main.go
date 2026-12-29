package main

import (
	"context"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/market"
	"my-go-exchange/internal/platform/app"
	"my-go-exchange/internal/platform/cache"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/database"
	"my-go-exchange/internal/platform/mq"
	"my-go-exchange/internal/platform/nosql"
)

func main() {
	cfg := config.Load(constant.ServiceMarket, constant.PortMarket)
	db, err := database.Open(cfg.PostgresConfig)
	if err != nil {
		panic(err)
	}
	mg := nosql.Open(cfg.MongoConfig)
	redis := cache.Open(cfg.RedisConfig)
	bus := mq.NewBus(cfg.KafkaConfig.Brokers)
	hub := market.NewHub()
	service := market.NewService(db, cfg, mg, redis, bus, hub)
	ctx := context.Background()
	service.Start(ctx)

	router := app.NewRouter(cfg.Mode)
	market.NewApi(cfg, service, hub).RegisterRoutes(router)
	app.Run(cfg, router)

}
