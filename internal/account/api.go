package account

import (
	"errors"
	"strconv"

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

// MemberRoutes 只允许访问当前会员的账户及委托，缺省环境为模拟盘。
func MemberRoutes(r *gin.Engine, prefix, secret string) *gin.RouterGroup {
	return r.Group(prefix, httpx.Auth(secret), httpx.RequireRole(constant.RoleUser), func(c *gin.Context) {
		for _, id := range c.QueryArray("member_id") {
			if id != strconv.FormatInt(c.GetInt64(constant.ContextUserID), 10) {
				httpx.Fail(c, constant.CodeForbidden, "only your own records are available")
				c.Abort()
				return
			}
		}
		raw := c.DefaultQuery(constant.ContextSimulation, "true")
		if len(c.QueryArray(constant.ContextSimulation)) > 1 || (raw != "true" && raw != "1" && raw != "false" && raw != "0") {
			httpx.Fail(c, constant.CodeBadRequest, "invalid is_sim")
			c.Abort()
			return
		}
		c.Set(constant.ContextSimulation, raw == "true" || raw == "1")
	})
}

func (a *Api) RegisterRoutes(r *gin.Engine) {
	for _, prefix := range []string{constant.APIPrefix + "/accounts", "/accounts"} {
		g := MemberRoutes(r, prefix, a.cfg.JWTConfig.Secret)
		g.POST("/simulation/init", a.initialize)
		a.registerMemberFunding(g)
		g.Use(func(c *gin.Context) {
			kind := c.DefaultQuery("type", constant.InstrumentTypeSpot)
			if kind != constant.InstrumentTypeSpot && ((kind != constant.AccountTypeContract && kind != constant.AccountTypeFunding) || c.GetBool(constant.ContextSimulation)) {
				httpx.Fail(c, constant.CodeBadRequest, "invalid account type")
				c.Abort()
			}
		})
		g.GET("", a.getAccount)
		g.GET("/transactions", a.listTransactions)
	}
}

func (a *Api) initialize(c *gin.Context) {
	if !c.GetBool(constant.ContextSimulation) {
		httpx.Fail(c, constant.CodeBadRequest, "simulation only")
		return
	}
	acc, err := a.service.InitializeSimulation(c.GetInt64(constant.ContextUserID))
	if err != nil {
		httpx.Fail(c, constant.CodeServerError, "simulation initialization failed")
		return
	}
	httpx.Success(c, acc)
}

func (a *Api) getAccount(c *gin.Context) {
	memberID := c.GetInt64(constant.ContextUserID)
	isSim := c.GetBool(constant.ContextSimulation)
	kind := c.DefaultQuery("type", constant.InstrumentTypeSpot)
	if asset := c.Query("asset"); asset != "" {
		acc, err := a.service.GetAccount(c.Request.Context(), memberID, asset, isSim, kind)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			httpx.Fail(c, constant.CodeNotFound, "account not found")
			return
		}
		if err != nil {
			httpx.Fail(c, constant.CodeServerError, "account query failed")
			return
		}
		httpx.Success(c, acc)
		return
	}
	accounts, total, err := a.service.ListAccounts(c.Request.Context(), memberID, isSim, kind)
	if err != nil {
		httpx.Fail(c, constant.CodeServerError, "account query failed")
		return
	}
	httpx.Success(c, gin.H{"accounts": accounts, "total": total})
}

func (a *Api) listTransactions(c *gin.Context) {
	page, size, ok := httpx.ParsePage(c)
	if !ok {
		httpx.Fail(c, constant.CodeBadRequest, "invalid pagination")
		return
	}
	asset := c.DefaultQuery("asset", c.Query("symbol"))
	kind := c.DefaultQuery("type", constant.InstrumentTypeSpot)
	txs, total, err := a.service.ListTransactions(c.Request.Context(), c.GetInt64(constant.ContextUserID), asset, c.GetBool(constant.ContextSimulation), kind, page, size)
	if err != nil {
		httpx.Fail(c, constant.CodeServerError, "transaction query failed")
		return
	}
	httpx.Success(c, gin.H{"transactions": txs, "total": total})
}
