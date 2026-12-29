package main

import (
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/member"
	"my-go-exchange/internal/platform/app"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/database"
)

func main() {
	cfg := config.Load(constant.ServiceMember, constant.PortMember)
	db, err := database.Open(cfg.PostgresConfig)
	if err != nil {
		panic(err)
	}
	svc := member.NewService(cfg, db)
	router := app.NewRouter(cfg.Mode)
	member.NewApi(cfg, svc).RegisterRoutes(router)
	if err := app.Run(cfg, router); err != nil {
		panic(err)
	}
}
