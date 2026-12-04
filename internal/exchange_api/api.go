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
	authed.POST("/order/place", a.placeOrder)
	authed.POST("/order/place/spot", a.placeSpot)
	authed.POST("/order/place/perpetual", a.placePerpetual)
	authed.POST("/order/cancel", a.cancelOrder)

	public.GET("/order/history", a.listHistory)
	authed.GET("/order/open")
	authed.GET("/order/cancelled")
	

}

func (a *Api) placeOrder(c *gin.Context) {
	var req PlaceOrderReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, 0, "")
		return
	}
}

func (a *Api) placeSpot(c *gin.Context) {
	var req PlaceSpotOrderReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, 0, "")
		return
	}
	token := httpx.GetToken(c)
	claim, err := auth.ParseToken(token, a.cfg.JWTConfig.Secret)
	if err != nil {
		httpx.Fail(c, 0, "auth failed")
		return
	}
	memberId := claim.Subject
	order, err := a.service.Spot(memberId, req)
	if err != nil {
		httpx.Fail(c, 0, err.Error())
		return
	}
	httpx.Success(c, order)
}

func (a *Api) placePerpetual(c *gin.Context) {
	var req PlacePerpetualOrderReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, 0, "")
		return
	}
	token := httpx.GetToken(c)
	claim, err := auth.ParseToken(token, a.cfg.JWTConfig.Secret)
	if err != nil {
		httpx.Fail(c, 0, "auth failed")
		return
	}
	memberId := claim.Subject
	order, err := a.service.Perpetual(memberId, req)
	if err != nil {
		httpx.Fail(c, 0, err.Error())
		return
	}
	httpx.Success(c, order)
}

func (a *Api) cancelOrder(c *gin.Context) {
	var req CancelOrderReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, 0, "")
		return
	}
	token := httpx.GetToken(c)
	claim, err := auth.ParseToken(token, a.cfg.JWTConfig.Secret)
	if err != nil {
		httpx.Fail(c, 0, "auth failed")
		return
	}
	memberId := claim.Subject
	err = a.service.CancelOrder(memberId, req.OrderID)
	if err != nil {
		httpx.Fail(c, 0, err.Error())
		return
	}
	httpx.Success(c, gin.H{"status": "ok"})
}

func (a *Api) listHistory(c *gin.Context) {
	token := httpx.GetToken(c)
	member, err := strconv.ParseInt(c.Query("member_id"), 10, 64)
	if err != nil {
		httpx.Fail(c, 0, "invalid member_id")
		return
	}
	symbol := c.Query("symbol")
	page, err := strconv.Atoi(c.Query("page"))
	if err != nil {
		httpx.Fail(c, 0, "invalid page")
		return
	}
	size, err := strconv.Atoi(c.Query("size"))
	if err != nil {
		httpx.Fail(c, 0, "invalid size")
		return
	}
	claim, err := auth.ParseToken(token, a.cfg.JWTConfig.Secret)
	if err != nil {
		httpx.Fail(c, 0, "auth failed")
		return
	}
	visitor := claim.Subject
	orders, total, err := a.service.ListHistory(visitor, member, symbol, page, size)
	if err != nil {
		httpx.Fail(c, 0, err.Error())
		return
	}
	httpx.Success(c, gin.H{
		"orders": orders,
		"total":  total,
	})
}
