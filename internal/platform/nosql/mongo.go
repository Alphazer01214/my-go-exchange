package nosql

import (
	"context"
	"fmt"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/platform/config"

	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func Open(cfg config.MongoConfig) *mongo.Database {
	ctx, cancel := context.WithTimeout(context.Background(), constant.MongoConnectTimeout)
	defer cancel()

	uri := fmt.Sprintf("%v:%v", cfg.Host, cfg.Port)
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		panic(err)
	}
	return client.Database(constant.MongoDatabase)
}
