package main

import (
	"my-go-exchange/internal/account"
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/platform/app"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/database"
	"my-go-exchange/internal/platform/mq"
)

func main() {
	cfg := config.Load(constant.ServiceAccount, constant.PortAccount)
	db, err := database.Open(cfg.PostgresConfig)
	if err != nil {
		panic(err)
	}
	bus := mq.NewBus(cfg.KafkaConfig.Brokers)
	defer bus.Close()
	svc := account.NewService(db, cfg, bus)
	router := app.NewRouter(cfg.Mode)
	account.NewApi(cfg, svc).RegisterRoutes(router)
	if err := app.Run(cfg, router); err != nil {
		panic(err)
	}
}
