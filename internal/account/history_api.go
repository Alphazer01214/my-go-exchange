package account

import (
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/platform/httpx"

	"github.com/gin-gonic/gin"
)

func (a *Api) registerHistory(g *gin.RouterGroup) {
	g.GET("/overview", func(c *gin.Context) {
		data, err := a.service.Overview(c.Request.Context(), c.GetInt64(constant.ContextUserID))
		accountResult(c, data, err)
	})
	g.GET("/assets", func(c *gin.Context) {
		rows, err := a.service.Assets(c.Request.Context())
		accountResult(c, gin.H{"assets": rows}, err)
	})
	for path, kind := range map[string]string{"deposit": constant.TxTypeDeposit, "withdraw": constant.TxTypeWithdraw} {
		g.GET("/"+path+"/channels", func(c *gin.Context) {
			accountResult(c, gin.H{"channels": []string{constant.ManualChannel}, "fee": "0", "requires_review": true}, nil)
		})
		g.GET("/"+path+"/:id", func(c *gin.Context) {
			id, ok := httpx.PathID(c)
			if !ok {
				return
			}
			r, err := a.service.FundDetail(c.Request.Context(), c.GetInt64(constant.ContextUserID), id, kind)
			accountResult(c, r, err)
		})
		key := "deposits"
		if kind == constant.TxTypeWithdraw {
			key = "withdrawals"
		}
		g.GET("/"+key, func(c *gin.Context) {
			p, n, ok := httpx.ParsePage(c)
			if !ok {
				httpx.Fail(c, constant.CodeBadRequest, "invalid pagination")
				return
			}
			rows, total, err := a.service.ListFundRequests(c.Request.Context(), c.GetInt64(constant.ContextUserID), kind, c.Query("asset"), p, n)
			accountResult(c, gin.H{key: rows, "total": total}, err)
		})
	}
	g.POST("/withdraw/:id/cancel", func(c *gin.Context) {
		id, ok := httpx.PathID(c)
		if !ok {
			return
		}
		r, err := a.service.CancelWithdrawal(c.Request.Context(), c.GetInt64(constant.ContextUserID), id)
		accountResult(c, r, err)
	})
	g.GET("/transfer/available", func(c *gin.Context) {
		amount, err := a.service.TransferAvailable(c.Request.Context(), c.GetInt64(constant.ContextUserID), c.Query("from_type"), c.Query("to_type"), c.Query("asset"))
		accountResult(c, gin.H{"available": amount}, err)
	})
	g.GET("/transfers", func(c *gin.Context) {
		p, n, ok := httpx.ParsePage(c)
		if !ok {
			httpx.Fail(c, constant.CodeBadRequest, "invalid pagination")
			return
		}
		rows, total, err := a.service.ListTransfers(c.Request.Context(), c.GetInt64(constant.ContextUserID), c.Query("asset"), p, n)
		accountResult(c, gin.H{"transfers": rows, "total": total}, err)
	})
}
