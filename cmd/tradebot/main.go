package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"my-go-exchange/internal/tradebot"
)

func main() {
	path := flag.String("config", "config/tradebot.yaml", "client configuration")
	mode := flag.String("mode", "run", "init, run, status, cancel or close-positions")
	profile := flag.String("profile", "", "smoke, light, normal, high or stress")
	duration := flag.Duration("duration", 0, "trading duration including ramp (0 runs continuously)")
	ramp := flag.Duration("ramp", -1, "override ramp duration")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := tradebot.Run(ctx, *path, *mode, *profile, *duration, *ramp); err != nil {
		log.Fatal(err)
	}
}
