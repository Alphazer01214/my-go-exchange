package account

import (
	"errors"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/httpx"
)

type Api struct {
	cfg     *config.Config
	service *Service
}

func NewApi(cfg *config.Config, s *Service) *Api { return &Api{cfg, s} }

func (a *Api) RegisterRoutes(r *gin.Engine) {
	for _, prefix := range []string{"/api/v1/accounts", "/accounts"} {
		g := httpx.Simulation(r, prefix, a.cfg.JWTConfig.Secret)
		g.POST("/simulation/init", a.initialize)
		g.GET("", a.getAccount)
		g.GET("/transactions", a.getTransactions)
	}
}

func (a *Api) initialize(c *gin.Context) {
	acc, err := a.service.InitializeSimulation(c.GetInt64("user_id"))
	if err != nil {
		httpx.Fail(c, 500, "simulation initialization failed")
		return
	}
	httpx.Success(c, acc)
}

func (a *Api) getAccount(c *gin.Context) {
	id := c.GetInt64("user_id")
	if asset := c.Query("asset"); asset != "" {
		acc, err := a.service.GetAccount(id, asset, true)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			httpx.Fail(c, 404, "account not found")
			return
		}
		if err != nil {
			httpx.Fail(c, 500, "account query failed")
			return
		}
		httpx.Success(c, acc)
		return
	}
	accounts, total, err := a.service.GetAccounts(id, true)
	if err != nil {
		httpx.Fail(c, 500, "account query failed")
		return
	}
	httpx.Success(c, gin.H{"accounts": accounts, "total": total})
}

func (a *Api) getTransactions(c *gin.Context) {
	p, n, ok := httpx.Page(c)
	if !ok {
		return
	}
	txs, total, err := a.service.GetTransactions(c.GetInt64("user_id"), c.DefaultQuery("asset", c.Query("symbol")), true, p, n)
	if err != nil {
		httpx.Fail(c, 500, "transaction query failed")
		return
	}
	httpx.Success(c, gin.H{"transactions": txs, "total": total})
}
