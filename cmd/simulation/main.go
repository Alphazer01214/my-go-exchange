package main

import (
	"context"
	"log"
	"os"
	"os/signal"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/mq"
	"my-go-exchange/internal/simulation"
	"my-go-exchange/internal/simulation/binance"
)

func main() {
	cfg := config.Load(constant.ServiceSimulation, constant.PortSimulation)
	if len(cfg.KafkaConfig.Brokers) == 0 {
		log.Fatal("missing kafka.brokers")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	bus := mq.NewBus(cfg.KafkaConfig.Brokers)
	defer bus.Close()
	client := binance.New(cfg.Binance.Endpoint, simulation.Service{Bus: bus})
	if err := client.Subscribe(ctx, cfg.Binance.Symbols); err != nil {
		log.Fatal(err)
	}
	if err := client.Start(ctx); err != nil {
		log.Fatal(err)
	}
}
