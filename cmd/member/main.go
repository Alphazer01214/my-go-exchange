package main

import (
	"my-go-exchange/internal/member"
	"my-go-exchange/internal/platform/app"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/database"
)

func main() {
	cfg := config.Load("member", "6001")
	db, err := database.Open(cfg.PostgresConfig)
	if err != nil {
		panic(err)
	}
	svc := member.NewService(cfg, db)
	router := app.NewRouter("dev")
	member.NewApi(cfg, svc).RegisterRoutes(router)
	if err := app.Run(cfg, router); err != nil {
		panic(err)
	}
}
