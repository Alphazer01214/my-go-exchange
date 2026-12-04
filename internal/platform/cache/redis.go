package cache

import (
	"my-go-exchange/internal/platform/config"
	"strconv"
)

import "github.com/redis/go-redis/v9"

func Open(cfg config.RedisConfig) *redis.Client {
	client := redis.NewClient(&redis.Options{
		Addr: cfg.Host + ":" + strconv.Itoa(cfg.Port),
	})
	//if err != nil {
	//	panic(err)
	//}
	return client
}
