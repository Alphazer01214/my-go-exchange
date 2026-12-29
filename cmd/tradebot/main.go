package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/database"
	"my-go-exchange/internal/platform/mq"
	"my-go-exchange/internal/tradebot"

	"github.com/shopspring/decimal"
)

func main() {
	pair := flag.String("test-pair", "", "require named local maker/taker test accounts")
	cancelOnly := flag.Bool("cancel-only", false, "仅撤销指定账户和品种的机器人挂单")
	duration := flag.Duration("duration", 0, "运行时长，例如 2m，默认持续运行")
	symbol := flag.String("symbol", "", "已上线的现货品种")
	maker := flag.Int64("maker", 0, "做市账户的会员 ID")
	taker := flag.Int64("taker", 0, "主动交易账户的会员 ID")
	price := flag.String("price", "", "参考价格")
	size := flag.String("amount", "", "首档标的数量")
	flag.Parse()
	mid, e1 := decimal.NewFromString(*price)
	qty, e2 := decimal.NewFromString(*size)
	if *duration < 0 || *symbol == "" || *maker <= 0 || *taker <= 0 || *maker == *taker || e1 != nil || e2 != nil || !mid.IsPositive() || !qty.IsPositive() {
		flag.Usage()
		os.Exit(2)
	}
	cfg := config.Load(constant.ServiceTradebot, "")
	if *pair != "" {
		p := cfg.PostgresConfig
		if (p.Host != "localhost" && p.Host != "127.0.0.1") || p.Port != 5432 || p.Database != "exchange" {
			log.Fatal("test pair requires local exchange database")
		}
	}
	db, err := database.Open(cfg.PostgresConfig)
	if err != nil {
		log.Fatal(err)
	}
	if *pair != "" {
		var count int64
		err := db.Table("members.member").Where("(id=? AND username=?) OR (id=? AND username=?)",
			*maker, *pair+"maker", *taker, *pair+"taker").Count(&count).Error
		if err != nil || count != 2 {
			log.Fatal("test account mismatch")
		}
	}
	bus := mq.NewBus(cfg.KafkaConfig.Brokers)
	defer bus.Close()
	bot, err := tradebot.New(db, cfg, bus, *symbol, *maker, *taker, mid, qty)
	if err != nil {
		log.Fatal(err)
	}
	if *cancelOnly {
		if err := bot.CancelOpen(); err != nil {
			log.Fatal(err)
		}
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *duration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, *duration)
		defer cancel()
	}
	log.Printf("tradebot running on %s", *symbol)
	bot.Run(ctx)
}
