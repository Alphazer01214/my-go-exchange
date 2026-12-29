package market

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/httpx"

	"github.com/gin-gonic/gin"
)

type Api struct {
	cfg     *config.Config
	service *Service
	hub     *Hub
}

func NewApi(cfg *config.Config, service *Service, hub *Hub) *Api {
	return &Api{cfg: cfg, service: service, hub: hub}
}

var marketSymbol = regexp.MustCompile(constant.MarketSymbolPattern)

func (a *Api) RegisterRoutes(r *gin.Engine) {
	public := r.Group(constant.APIPrefix + "/market")
	public.GET("/ws", a.websocket)
	public.GET("/instruments", a.listInstruments)
	public.Use(func(c *gin.Context) {
		symbol := c.Query("symbol")
		if len(symbol) > constant.MaxSymbolLength || !marketSymbol.MatchString(symbol) || (!a.cfg.Internal(symbol) && !a.cfg.SupportsSpot(symbol, true)) {
			httpx.Fail(c, constant.CodeBadRequest, "invalid symbol")
			c.Abort()
		}
	})
	public.GET("/mark", a.getMark)
	public.GET("/ticker", a.getTicker)
	public.GET("/plate", a.getPlate)

	public.GET("/trades", a.listTrades)
	public.GET("/kline", a.listKLines)
}

func (a *Api) listInstruments(c *gin.Context) {
	kind := c.DefaultQuery("type", constant.InstrumentTypeSpot)
	if kind != constant.InstrumentTypeSpot && kind != constant.InstrumentTypePerpetual {
		httpx.Fail(c, constant.CodeBadRequest, "unknown instrument type")
		return
	}
	items, err := a.service.ListInstruments(c.Request.Context(), kind, c.Query("symbol"))
	if err != nil {
		httpx.Fail(c, constant.CodeServerError, "instrument query failed")
		return
	}
	c.JSON(http.StatusOK, items)
}

func (a *Api) getMark(c *gin.Context) {
	symbol := c.Query("symbol")
	if !a.cfg.Perpetual(symbol) {
		httpx.Fail(c, constant.CodeBadRequest, "expected perpetual symbol")
		return
	}
	mark, err := a.service.GetMark(c.Request.Context(), symbol)
	if err != nil {
		httpx.Fail(c, constant.CodeUnavailable, "mark not available")
		return
	}
	c.JSON(http.StatusOK, mark)
}

func (a *Api) getTicker(c *gin.Context) {
	raw, err := a.service.GetTicker(c.Request.Context(), c.Query("symbol"))
	if errors.Is(err, ErrSnapshotUnavailable) {
		httpx.Fail(c, constant.CodeNotFound, "ticker not available")
		return
	}
	if err != nil {
		httpx.Fail(c, constant.CodeUnavailable, "market cache unavailable")
		return
	}
	c.Data(http.StatusOK, "application/json", raw)
}

func (a *Api) getPlate(c *gin.Context) {
	plate, err := a.service.GetPlate(c.Request.Context(), c.Query("symbol"))
	if errors.Is(err, ErrSnapshotUnavailable) {
		httpx.Fail(c, constant.CodeNotFound, "plate not available")
		return
	}
	if err != nil {
		httpx.Fail(c, constant.CodeUnavailable, "market cache unavailable")
		return
	}
	c.JSON(http.StatusOK, plate)
}

func (a *Api) listTrades(c *gin.Context) {
	limit, err := strconv.Atoi(c.DefaultQuery("limit", constant.DefaultHistoryLimit))
	if err != nil || limit < 1 || limit > constant.MaxHistoryLimit {
		httpx.Fail(c, constant.CodeBadRequest, "invalid limit or period")
		return
	}
	trades, err := a.service.ListTrades(c.Request.Context(), c.Query("symbol"), limit)
	if err != nil {
		httpx.Fail(c, constant.CodeUnavailable, "market history unavailable")
		return
	}
	c.JSON(http.StatusOK, trades)
}

func (a *Api) listKLines(c *gin.Context) {
	limit, err := strconv.Atoi(c.DefaultQuery("limit", constant.DefaultHistoryLimit))
	if err != nil || limit < 1 || limit > constant.MaxHistoryLimit || c.DefaultQuery("period", constant.KlinePeriod1m) != constant.KlinePeriod1m {
		httpx.Fail(c, constant.CodeBadRequest, "invalid limit or period")
		return
	}
	bars, err := a.service.ListKLines(c.Request.Context(), c.Query("symbol"), limit)
	if err != nil {
		httpx.Fail(c, constant.CodeUnavailable, "market history unavailable")
		return
	}
	c.JSON(http.StatusOK, bars)
}
