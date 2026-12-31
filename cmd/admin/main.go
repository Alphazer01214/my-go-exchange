package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"flag"
	"log"
	"os"

	"my-go-exchange/internal/admin"
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/app"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/database"
)

func main() {
	initial := flag.String("init-admin", "", "create first administrator and exit; read password from stdin")
	flag.Parse()
	cfg := config.Load(constant.ServiceAdmin, constant.PortAdmin)
	db, err := database.Open(cfg.PostgresConfig)
	if err != nil {
		log.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	if !db.Migrator().HasColumn(&entity.Admin{}, "session_hash") || !db.Migrator().HasTable(&entity.AdminOperationLog{}) || !db.Migrator().HasTable(&entity.FundRequest{}) {
		log.Fatal("admin schema unavailable; apply sql/init.sql before starting admin")
	}
	svc := admin.NewService(db)
	if *initial != "" {
		scanner := bufio.NewScanner(os.Stdin)
		if !scanner.Scan() {
			log.Fatal("admin password required on stdin")
		}
		if err := svc.Bootstrap(context.Background(), *initial, scanner.Text()); err != nil {
			log.Fatal(err)
		}
		log.Print("initial administrator created")
		return
	}
	secret := os.Getenv(constant.AdminTokenSecretEnv)
	if secret == "" {
		secret = rand.Text() + rand.Text()
	}
	if len(secret) < constant.AdminMinSecretBytes || secret == cfg.JWTConfig.Secret {
		log.Fatal("use an independent admin signing secret of at least 32 bytes")
	}
	router := app.NewRouter(cfg.Mode)
	admin.NewApi(svc, secret).RegisterRoutes(router)
	if err := app.Run(cfg, router); err != nil {
		log.Fatal(err)
	}
}
