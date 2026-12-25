package market

import (
	"encoding/json"
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/httpx"
	"regexp"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type Api struct {
	service *Service
	cfg     *config.Config
	hub     *Hub
}

func NewApi(service *Service, cfg *config.Config, hub *Hub) *Api {
	return &Api{service: service, cfg: cfg, hub: hub}
}

var marketSymbol = regexp.MustCompile("^[A-Za-z0-9_-]+(/[A-Za-z0-9_-]+)?$")

func (a *Api) RegisterRoutes(r *gin.Engine) {
	public := r.Group("/api/v1/market")
	public.GET("/ws", a.websocket)
	public.GET("/instruments", a.instruments)
	public.Use(func(c *gin.Context) {
		symbol := c.Query("symbol")
		if len(symbol) > 64 || !marketSymbol.MatchString(symbol) {
			httpx.Fail(c, 400, "invalid symbol")
			c.Abort()
		}
	})
	public.GET("/ticker", a.ticker)
	public.GET("/plate", a.plate)
	public.GET("/trades", func(c *gin.Context) { a.history(c, "trade_"+c.Query("symbol"), "timestamp") })
	public.GET("/kline", func(c *gin.Context) { a.history(c, "kline_"+c.Query("symbol")+"_1m", "open_at") })
}

func (a *Api) instruments(c *gin.Context) {
	if c.DefaultQuery("type", "spot") != constant.InstrumentTypeSpot {
		httpx.Fail(c, 400, "simulation supports spot only")
		return
	}
	q := a.service.db.WithContext(c.Request.Context()).Where("type=? AND enable AND enable_exchange AND symbol IN ?", constant.InstrumentTypeSpot, a.cfg.Binance.Symbols)
	if symbol := c.Query("symbol"); symbol != "" {
		q = q.Where("symbol=?", symbol)
	}
	var items []entity.Instrument
	if err := q.Order("symbol").Find(&items).Error; err != nil {
		httpx.Fail(c, 500, "instrument query failed")
		return
	}
	c.JSON(200, items)
}

func (a *Api) history(c *gin.Context, collection, field string) {
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "100"))
	if err != nil || limit < 1 || limit > 500 || (field == "open_at" && c.DefaultQuery("period", "1m") != "1m") {
		httpx.Fail(c, 400, "invalid limit or period")
		return
	}
	ctx := c.Request.Context()
	cursor, err := a.service.mongo.Collection(collection).Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{Key: field, Value: -1}, {Key: "_id", Value: -1}}).SetLimit(int64(limit)).SetProjection(bson.M{"_id": 0}))
	if err != nil {
		httpx.Fail(c, 503, "market history unavailable")
		return
	}
	defer cursor.Close(ctx)
	docs := []bson.M{}
	if err := cursor.All(ctx, &docs); err != nil {
		httpx.Fail(c, 503, "market history unavailable")
		return
	}
	c.JSON(200, docs)
}

func (a *Api) ticker(c *gin.Context) {
	raw, err := a.service.redis.HGet(c.Request.Context(), "ticker", c.Query("symbol")).Bytes()
	if err == redis.Nil {
		httpx.Fail(c, 404, "ticker not available")
		return
	}
	if err != nil {
		httpx.Fail(c, 503, "market cache unavailable")
		return
	}
	c.Data(200, "application/json", raw)
}

func (a *Api) plate(c *gin.Context) {
	data, err := a.service.redis.HMGet(c.Request.Context(), "market:plate"+c.Query("symbol"), "bid", "ask").Result()
	if err != nil {
		httpx.Fail(c, 503, "market cache unavailable")
		return
	}
	if data[0] == nil || data[1] == nil {
		httpx.Fail(c, 404, "plate not available")
		return
	}
	c.JSON(200, gin.H{"bid": json.RawMessage(data[0].(string)), "ask": json.RawMessage(data[1].(string))})
}
