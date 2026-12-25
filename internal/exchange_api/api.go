package exchange_api

import (
	"errors"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/httpx"
	"regexp"
	"slices"
)

var ErrClientConflict = errors.New("client_id already used for a different order")
var number = regexp.MustCompile("^[0-9]{1,20}([.][0-9]{1,18})?$")

func validNumber(raw string) bool              { return number.MatchString(raw) }
func (s *Service) supports(symbol string) bool { return slices.Contains(s.cfg.Binance.Symbols, symbol) }

type Api struct {
	cfg     *config.Config
	service *Service
}

func NewApi(cfg *config.Config, service *Service) *Api { return &Api{cfg, service} }

func (a *Api) RegisterRoutes(r *gin.Engine) {
	for _, prefix := range []string{"/api/v1/exchange", "/exchange"} {
		g := httpx.Simulation(r, prefix, a.cfg.JWTConfig.Secret)
		g.POST("/order/place/spot", a.placeSpot)
		g.POST("/order/place/perpetual", func(c *gin.Context) { httpx.Fail(c, 400, "simulation supports spot limit orders only") })
		g.POST("/order/cancel", a.cancelOrder)
		g.POST("/order/cancel-all", a.cancelAll)
		g.GET("/order/open", a.listOpen)
		g.GET("/order/cancelled", a.listCancelled)
		g.GET("/order/history", a.listHistory)
		g.GET("/order/:order_id", a.single)
		g.GET("/order/:order_id/trades", a.trades)
		g.GET("/trades", a.trades)
	}
}

func respond(c *gin.Context, data any, err error) {
	switch {
	case err == nil:
		httpx.Success(c, data)
	case errors.Is(err, ErrClientConflict):
		httpx.Fail(c, 409, err.Error())
	case errors.Is(err, gorm.ErrRecordNotFound):
		httpx.Fail(c, 404, "record not found")
	case errors.Is(err, constant.ErrAccountInsufficientBalance), errors.Is(err, ErrInvalidRequest):
		httpx.Fail(c, 400, err.Error())
	default:
		httpx.Fail(c, 500, "exchange operation failed")
	}
}

func (a *Api) placeSpot(c *gin.Context) {
	var req PlaceSpotOrderReq
	if c.ShouldBindJSON(&req) != nil {
		httpx.Fail(c, 400, "expected a simulated spot order")
		return
	}
	// req := body.PlaceSpotOrderReq
	// req.IsSim = true
	o, err := a.service.Spot(c.GetInt64("user_id"), req)
	respond(c, o, err)
}

func (s *Service) orders(memberID int64) *gorm.DB {
	return s.db.Model(&entity.Order{}).Where("member_id=? AND is_simulation=? AND instrument_type=?", memberID, true, constant.InstrumentTypeSpot)
}

func (a *Api) cancelOrder(c *gin.Context) {
	var req CancelOrderReq
	if c.ShouldBindJSON(&req) != nil || req.OrderID == "" {
		httpx.Fail(c, 400, "invalid order_id")
		return
	}
	err := a.service.CancelSimulation(c.GetInt64("user_id"), req.OrderID)
	respond(c, gin.H{"status": "ok", "order_id": req.OrderID}, err)
}

func (s *Service) CancelSimulation(id int64, orderID string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var o entity.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("member_id=? AND is_simulation=? AND instrument_type=? AND order_id=?", id, true, constant.InstrumentTypeSpot, orderID).First(&o).Error; err != nil {
			return err
		}
		if o.Status == constant.OrderStatusCancelled {
			return nil
		}
		if o.Status != constant.OrderStatusNew && o.Status != constant.OrderStatusPartial {
			return ErrInvalidRequest
		}
		return enqueue(tx, o.OrderID, constant.TopicCancelOrder)
	})
}

func (a *Api) single(c *gin.Context) {
	var o entity.Order
	err := a.service.orders(c.GetInt64("user_id")).Where("order_id=?", c.Param("order_id")).First(&o).Error
	respond(c, o, err)
}

func (a *Api) cancelAll(c *gin.Context) {
	var req struct {
		Symbol string `json:"symbol" binding:"required"`
	}
	if c.ShouldBindJSON(&req) != nil {
		httpx.Fail(c, 400, "symbol required")
		return
	}
	ids, err := a.service.CancelAllSimulation(c.GetInt64("user_id"), req.Symbol)
	respond(c, gin.H{"order_ids": ids, "count": len(ids)}, err)
}

func (a *Api) listOpen(c *gin.Context) {
	orders, err := a.service.ListOpen(c.GetInt64("user_id"), c.Query("symbol"))
	respond(c, orders, err)
}

func (a *Api) listCancelled(c *gin.Context) {
	orders, err := a.service.ListCancelled(c.GetInt64("user_id"), c.Query("symbol"))
	respond(c, orders, err)
}

func (a *Api) listHistory(c *gin.Context) {
	p, n, ok := httpx.Page(c)
	if !ok {
		return
	}
	id := c.GetInt64("user_id")
	orders, total, err := a.service.ListHistory(id, id, c.Query("symbol"), p, n)
	respond(c, gin.H{"orders": orders, "total": total}, err)
}

func (a *Api) trades(c *gin.Context) {
	p, n, ok := httpx.Page(c)
	if !ok {
		return
	}
	own := a.service.orders(c.GetInt64("user_id"))
	if id := c.Param("order_id"); id != "" {
		var o entity.Order
		if err := own.Session(&gorm.Session{}).Where("order_id=?", id).First(&o).Error; err != nil {
			respond(c, nil, err)
			return
		}
		own = own.Where("order_id=?", id)
	}
	if symbol := c.Query("symbol"); symbol != "" {
		own = own.Where("symbol=?", symbol)
	}
	q := a.service.db.Model(&entity.TradeDetail{}).Where("order_id IN (?)", own.Select("order_id"))
	var total int64
	if err := q.Count(&total).Error; err != nil {
		respond(c, nil, err)
		return
	}
	var trades []entity.TradeDetail
	err := q.Order("timestamp DESC, trade_id DESC").Offset((p - 1) * n).Limit(n).Find(&trades).Error
	respond(c, gin.H{"trades": trades, "total": total}, err)
}
