package main

import "my-go-exchange/internal/platform/config"

func main() {
	cfg := config.Load("config.yaml")
	_ = cfg // TODO: 初始化数据库连接并启动 member_center 服务
}
