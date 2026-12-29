package main

import (
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/platform/app"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/database"
	"my-go-exchange/internal/platform/mq"
	"my-go-exchange/internal/settlement"
)

func main() {
	cfg := config.Load(constant.ServiceSettlement, constant.PortSettlement)
	db, err := database.Open(cfg.PostgresConfig)
	if err != nil {
		panic(err)
	}
	bus := mq.NewBus(cfg.KafkaConfig.Brokers)
	defer bus.Close()
	settlement.NewService(db, cfg, bus).Start()
	if err := app.Run(cfg, app.NewRouter(cfg.Mode)); err != nil {
		panic(err)
	}
}
