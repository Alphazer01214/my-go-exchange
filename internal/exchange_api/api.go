package exchange_api

import (
	"errors"

	"my-go-exchange/internal/account"
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/httpx"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type Api struct {
	cfg     *config.Config
	service *Service
}

func NewApi(cfg *config.Config, service *Service) *Api {
	return &Api{cfg: cfg, service: service}
}

func (a *Api) RegisterRoutes(r *gin.Engine) {
	for _, prefix := range []string{constant.APIPrefix + "/exchange", "/exchange"} {
		g := account.MemberRoutes(r, prefix, a.cfg.JWTConfig.Secret)
		g.POST("/order/place/spot", a.placeSpot)
		g.POST("/order/place/perpetual", a.placePerpetual)
		g.POST("/order/cancel", a.cancelOrder)
		g.POST("/order/cancel-all", a.cancelAll)
		g.GET("/order/open", a.listOpen)
		g.GET("/order/cancelled", a.listCancelled)
		g.GET("/order/history", a.listHistory)
		g.GET("/order/:order_id", a.getOrder)
		g.GET("/order/:order_id/trades", a.listTrades)
		g.GET("/trades", a.listTrades)
		g.GET("/positions", a.listPositions)
		g.GET("/risk", a.getRisk)
	}
}

func respond(c *gin.Context, data any, err error) {
	switch {
	case err == nil:
		httpx.Success(c, data)
	case errors.Is(err, ErrClientConflict), errors.Is(err, ErrLegacyReserve):
		httpx.Fail(c, constant.CodeConflict, err.Error())
	case errors.Is(err, ErrMarkUnavailable):
		httpx.Fail(c, constant.CodeUnavailable, err.Error())
	case errors.Is(err, gorm.ErrRecordNotFound):
		httpx.Fail(c, constant.CodeNotFound, "record not found")
	case errors.Is(err, constant.ErrAccountInsufficientBalance), errors.Is(err, ErrInvalidRequest),
		errors.Is(err, constant.ErrPositionInsufficientAmount), errors.Is(err, constant.ErrPositionInvalidLeverage):
		httpx.Fail(c, constant.CodeBadRequest, err.Error())
	default:
		httpx.Fail(c, constant.CodeServerError, "exchange operation failed")
	}
}

func (a *Api) placeSpot(c *gin.Context) {
	isSim := c.GetBool(constant.ContextSimulation)
	req := PlaceSpotOrderReq{IsSim: isSim}
	if c.ShouldBindJSON(&req) != nil || (c.Query(constant.ContextSimulation) != "" && req.IsSim != isSim) {
		httpx.Fail(c, constant.CodeBadRequest, "invalid spot order")
		return
	}
	order, err := a.service.Spot(c.GetInt64(constant.ContextUserID), req)
	respond(c, order, err)
}

func (a *Api) placePerpetual(c *gin.Context) {
	isSim := c.GetBool(constant.ContextSimulation)
	req := PlacePerpetualOrderReq{IsSim: isSim}
	if c.ShouldBindJSON(&req) != nil || req.IsSim || (c.Query(constant.ContextSimulation) != "" && req.IsSim != isSim) {
		httpx.Fail(c, constant.CodeBadRequest, "perpetual orders require is_sim=false")
		return
	}
	order, err := a.service.Perpetual(c.GetInt64(constant.ContextUserID), req)
	respond(c, order, err)
}

func (a *Api) cancelOrder(c *gin.Context) {
	var req CancelOrderReq
	if c.ShouldBindJSON(&req) != nil || req.OrderID == "" {
		httpx.Fail(c, constant.CodeBadRequest, "invalid order_id")
		return
	}
	if c.Query(constant.ContextSimulation) != "" {
		isSim := c.GetBool(constant.ContextSimulation)
		if req.IsSim != nil && *req.IsSim != isSim {
			httpx.Fail(c, constant.CodeBadRequest, "conflicting is_sim")
			return
		}
		req.IsSim = &isSim
	}
	err := a.service.requestCancel(c.GetInt64(constant.ContextUserID), req.OrderID, req.IsSim)
	respond(c, gin.H{"status": "ok", "order_id": req.OrderID}, err)
}

func (a *Api) cancelAll(c *gin.Context) {
	isSim := c.GetBool(constant.ContextSimulation)
	req := CancelAllReq{IsSim: isSim}
	if c.ShouldBindJSON(&req) != nil || (c.Query(constant.ContextSimulation) != "" && req.IsSim != isSim) {
		httpx.Fail(c, constant.CodeBadRequest, "invalid cancel-all request")
		return
	}
	ids, err := a.service.CancelAll(c.GetInt64(constant.ContextUserID), req.Symbol, req.IsSim)
	respond(c, gin.H{"order_ids": ids, "count": len(ids)}, err)
}

func (a *Api) listOpen(c *gin.Context) {
	orders, err := a.service.ListOpen(c.Request.Context(), c.GetInt64(constant.ContextUserID), c.Query("symbol"), c.GetBool(constant.ContextSimulation))
	respond(c, orders, err)
}

func (a *Api) listCancelled(c *gin.Context) {
	orders, err := a.service.ListCancelled(c.Request.Context(), c.GetInt64(constant.ContextUserID), c.Query("symbol"), c.GetBool(constant.ContextSimulation))
	respond(c, orders, err)
}

func (a *Api) listHistory(c *gin.Context) {
	page, size, ok := httpx.ParsePage(c)
	if !ok {
		httpx.Fail(c, constant.CodeBadRequest, "invalid pagination")
		return
	}
	orders, total, err := a.service.ListHistory(c.Request.Context(), c.GetInt64(constant.ContextUserID), c.Query("symbol"), c.GetBool(constant.ContextSimulation), page, size)
	respond(c, gin.H{"orders": orders, "total": total}, err)
}

func (a *Api) getOrder(c *gin.Context) {
	order, err := a.service.GetOrder(c.Request.Context(), c.GetInt64(constant.ContextUserID), c.Param("order_id"), c.GetBool(constant.ContextSimulation))
	respond(c, order, err)
}

func (a *Api) listTrades(c *gin.Context) {
	page, size, ok := httpx.ParsePage(c)
	if !ok {
		httpx.Fail(c, constant.CodeBadRequest, "invalid pagination")
		return
	}
	trades, total, err := a.service.ListTrades(c.Request.Context(), c.GetInt64(constant.ContextUserID), c.Query("symbol"), c.Param("order_id"), c.GetBool(constant.ContextSimulation), page, size)
	respond(c, gin.H{"trades": trades, "total": total}, err)
}

func (a *Api) listPositions(c *gin.Context) {
	if c.GetBool(constant.ContextSimulation) {
		httpx.Fail(c, constant.CodeBadRequest, "positions require is_sim=false")
		return
	}
	positions, err := a.service.ListPositions(c.Request.Context(), c.GetInt64(constant.ContextUserID), c.Query("symbol"))
	respond(c, positions, err)
}

func (a *Api) getRisk(c *gin.Context) {
	asset := c.Query("asset")
	if c.GetBool(constant.ContextSimulation) || asset == "" {
		httpx.Fail(c, constant.CodeBadRequest, "contract asset and is_sim=false required")
		return
	}
	risk, err := a.service.GetRisk(c.Request.Context(), c.GetInt64(constant.ContextUserID), asset)
	respond(c, risk, err)
}
