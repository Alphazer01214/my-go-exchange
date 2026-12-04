package main

import "my-go-exchange/internal/platform/config"

func main() {
	cfg := config.Load("config.yaml")
	_ = cfg // TODO: 执行 sql/init.sql 迁移
}
