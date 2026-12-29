package main

import (
	"log"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/platform/app"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/database"
	"my-go-exchange/internal/social"
)

func main() {
	cfg := config.Load(constant.ServiceSocial, constant.PortSocial)
	if cfg.JWTConfig.Secret == "" {
		log.Fatal("missing jwt.secret")
	}
	db, err := database.Open(cfg.PostgresConfig)
	if err != nil {
		log.Fatal(err)
	}
	router := app.NewRouter(cfg.Mode)
	if err := router.SetTrustedProxies(nil); err != nil {
		log.Fatal(err)
	}
	social.NewApi(cfg, social.NewService(db)).RegisterRoutes(router)
	if err := app.Run(cfg, router); err != nil {
		log.Fatal(err)
	}
}
