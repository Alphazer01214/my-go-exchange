package account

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

func NewApi(cfg *config.Config, s *Service) *Api {
	return &Api{
		cfg:     cfg,
		service: s,
	}
}

func (a *Api) RegisterRoutes(r *gin.Engine) {
	authed := r.Group("/accounts", httpx.Auth(a.cfg.JWTConfig.Secret))
	authed.GET("", a.getAccount)
	authed.GET("/transactions", a.getTransactions)
	authed.GET("/withdrawals", a.getWithdrawals)
	authed.POST("/deposit", a.deposit)
	authed.POST("/withdraw", a.withdraw)
	authed.POST("/create", a.createAccount)

	authed.POST("/withdraw_chain", a.withdrawChain)

}

func (a *Api) createAccount(c *gin.Context) {
	token := c.GetHeader("Authorization")
	claim, err := auth.ParseToken(token, a.cfg.JWTConfig.Secret)
	if err != nil {
		httpx.Fail(c, 0, "invalid token")
		return
	}
	id := claim.Subject
	var req CreateAccountReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, 0, err.Error())
		return
	}
	acc, err := a.service.CreateAccount(id, req.Asset, req.IsSim)
	if err != nil {
		httpx.Fail(c, 0, err.Error())
		return
	}
	httpx.Success(c, acc)
}

func (a *Api) getAccount(c *gin.Context) {
	token := c.GetHeader("Authorization")
	claim, err := auth.ParseToken(token, a.cfg.JWTConfig.Secret)
	if err != nil {
		httpx.Fail(c, 0, "invalid token")
		return
	}
	id := claim.Subject
	asset := c.Query("asset")
	isSim, _ := strconv.ParseBool(c.Query("is_sim"))
	if asset == "" {
		accounts, total, err := a.service.GetAccounts(id, isSim)
		if err != nil {
			httpx.Fail(c, 0, err.Error())
			return
		}
		httpx.Success(c, gin.H{
			"total":    total,
			"accounts": accounts,
		})
		return
	}
	acc, err := a.service.GetAccount(id, asset, isSim)
	if err != nil {
		httpx.Fail(c, 0, err.Error())
		return
	}
	httpx.Success(c, acc)

}

func (a *Api) getTransactions(c *gin.Context) {
	token := c.GetHeader("Authorization")
	claim, err := auth.ParseToken(token, a.cfg.JWTConfig.Secret)
	if err != nil {
		httpx.Fail(c, 0, "invalid token")
		return
	}
	id := claim.Subject
	symbol := c.Query("symbol")
	isSim, _ := strconv.ParseBool(c.Query("is_sim"))
	page, _ := strconv.Atoi(c.Query("page"))
	size, _ := strconv.Atoi(c.Query("size"))
	txs, total, err := a.service.GetTransactions(id, symbol, isSim, page, size)
	if err != nil {
		httpx.Fail(c, 0, err.Error())
		return
	}
	httpx.Success(c, gin.H{
		"total":        total,
		"transactions": txs,
	})
}

func (a *Api) getWithdrawals(c *gin.Context) {
	token := c.GetHeader("Authorization")
	claim, err := auth.ParseToken(token, a.cfg.JWTConfig.Secret)
	if err != nil {
		httpx.Fail(c, 0, "invalid token")
		return
	}
	id := claim.Subject
	symbol := c.Query("symbol")
	isSim, _ := strconv.ParseBool(c.Query("is_sim"))
	page, _ := strconv.Atoi(c.Query("page"))
	size, _ := strconv.Atoi(c.Query("size"))
	withdrawals, total, err := a.service.GetWithdrawals(id, symbol, isSim, page, size)
	if err != nil {
		httpx.Fail(c, 0, err.Error())
		return
	}
	httpx.Success(c, gin.H{
		"total":       total,
		"withdrawals": withdrawals,
	})
}

func (a *Api) withdraw(c *gin.Context) {
	token := c.GetHeader("Authorization")
	claim, err := auth.ParseToken(token, a.cfg.JWTConfig.Secret)
	if err != nil {
		httpx.Fail(c, 0, "invalid token")
		return
	}
	id := claim.Subject
	var req WithdrawReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, 0, err.Error())
		return
	}
	err = a.service.Withdraw(id, req)
	if err != nil {
		httpx.Fail(c, 0, err.Error())
		return
	}
	httpx.Success(c, gin.H{
		"message": "withdraw request submitted",
	})
}

func (a *Api) deposit(c *gin.Context) {
	token := c.GetHeader("Authorization")
	claim, err := auth.ParseToken(token, a.cfg.JWTConfig.Secret)
	if err != nil {
		httpx.Fail(c, 0, "invalid token")
		return
	}
	var req DepositReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, 0, err.Error())
		return
	}
	err = a.service.Deposit(claim.Subject, req)
	if err != nil {
		httpx.Fail(c, 0, err.Error())
		return
	}
	httpx.Success(c, gin.H{
		"message": "deposit request submitted",
	})
}

func (a *Api) withdrawChain(c *gin.Context) {
	token := c.GetHeader("Authorization")
	claim, err := auth.ParseToken(token, a.cfg.JWTConfig.Secret)
	if err != nil {
		httpx.Fail(c, 0, "invalid token")
		return
	}
	id := claim.Subject
	var req WithdrawReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, 0, err.Error())
		return
	}
	err = a.service.WithdrawChain(id, req)
	if err != nil {
		httpx.Fail(c, 0, err.Error())
		return
	}
	httpx.Success(c, gin.H{
		"message": "withdraw request submitted",
	})
}
