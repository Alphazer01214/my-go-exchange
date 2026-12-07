package exchange_api

import (
	"my-go-exchange/internal/platform/auth"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/httpx"
	"strconv"

	"github.com/gin-gonic/gin"
)

type Api struct {
	cfg     *config.Config
	service *Service
}

func (a *Api) RegisterRoutes(r *gin.Engine) {
	public := r.Group("/exchange")
	authed := r.Group("/exchange", httpx.Auth(a.cfg.JWTConfig.Secret))
	authed.POST("/order/place/spot", a.placeSpot)
	authed.POST("/order/place/perpetual", a.placePerpetual)
	authed.POST("/order/cancel", a.cancelOrder)
	authed.GET("/order/open", a.listOpen)
	authed.GET("/order/cancelled", a.listCancelled)

	public.GET("/order/history", a.listHistory)
}

func (a *Api) placeSpot(c *gin.Context) {
	var req PlaceSpotOrderReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.CodeBadRequest, "invalid request")
		return
	}
	memberID, ok := a.memberID(c)
	if !ok {
		return
	}
	order, err := a.service.Spot(memberID, req)
	if err != nil {
		httpx.Fail(c, httpx.CodeBadRequest, err.Error())
		return
	}
	httpx.Success(c, order)
}

func (a *Api) placePerpetual(c *gin.Context) {
	var req PlacePerpetualOrderReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.CodeBadRequest, "invalid request")
		return
	}
	memberID, ok := a.memberID(c)
	if !ok {
		return
	}
	order, err := a.service.Perpetual(memberID, req)
	if err != nil {
		httpx.Fail(c, httpx.CodeBadRequest, err.Error())
		return
	}
	httpx.Success(c, order)
}

func (a *Api) cancelOrder(c *gin.Context) {
	var req CancelOrderReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.CodeBadRequest, "invalid request")
		return
	}
	memberID, ok := a.memberID(c)
	if !ok {
		return
	}
	if err := a.service.CancelOrder(memberID, req.OrderID); err != nil {
		httpx.Fail(c, httpx.CodeBadRequest, err.Error())
		return
	}
	httpx.Success(c, gin.H{"status": "ok"})
}

func (a *Api) listOpen(c *gin.Context) {
	memberID, ok := a.memberID(c)
	if !ok {
		return
	}
	orders, err := a.service.ListOpen(memberID, c.Query("symbol"))
	if err != nil {
		httpx.Fail(c, httpx.CodeServerError, err.Error())
		return
	}
	httpx.Success(c, orders)
}

func (a *Api) listCancelled(c *gin.Context) {
	memberID, ok := a.memberID(c)
	if !ok {
		return
	}
	orders, err := a.service.ListCancelled(memberID, c.Query("symbol"))
	if err != nil {
		httpx.Fail(c, httpx.CodeServerError, err.Error())
		return
	}
	httpx.Success(c, orders)
}

func (a *Api) listHistory(c *gin.Context) {
	memberID, err := strconv.ParseInt(c.Query("member_id"), 10, 64)
	if err != nil {
		httpx.Fail(c, httpx.CodeBadRequest, "invalid member_id")
		return
	}
	visitorID, ok := a.memberID(c)
	if !ok {
		return
	}
	page := intQuery(c, "page", 1)
	size := intQuery(c, "size", 20)
	if size > 100 {
		size = 100
	}
	orders, total, err := a.service.ListHistory(visitorID, memberID, c.Query("symbol"), page, size)
	if err != nil {
		httpx.Fail(c, httpx.CodeServerError, err.Error())
		return
	}
	httpx.Success(c, gin.H{
		"orders": orders,
		"total":  total,
	})
}

func (a *Api) memberID(c *gin.Context) (int64, bool) {
	claim, err := auth.ParseToken(httpx.GetToken(c), a.cfg.JWTConfig.Secret)
	if err != nil {
		httpx.Fail(c, httpx.CodeUnauthorized, "auth failed")
		return 0, false
	}
	return claim.Subject, true
}

func intQuery(c *gin.Context, key string, def int) int {
	raw := c.Query(key)
	if raw == "" {
		return def
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 1 {
		return def
	}
	return v
}
