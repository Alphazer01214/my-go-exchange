package account

import (
	"context"
	"errors"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/platform/httpx"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// These routes share the same authenticated member scope as balances and orders.
func (a *Api) registerMemberFunding(g *gin.RouterGroup) {
	internal := g.Group("", func(c *gin.Context) {
		if c.GetBool(constant.ContextSimulation) {
			httpx.Fail(c, constant.CodeBadRequest, "internal account requires is_sim=false")
			c.Abort()
		}
	})
	internal.GET("/status", func(c *gin.Context) {
		result, err := a.service.AccountStatus(c.Request.Context(), c.GetInt64(constant.ContextUserID))
		accountResult(c, result, err)
	})
	internal.POST("/open", memberPost(a.service.OpenAccount))
	internal.POST("/contract/open", memberPost(a.service.OpenContract))
	internal.POST("/deposit", memberPost(a.service.Deposit))
	internal.POST("/withdraw", memberPost(a.service.Withdraw))
	a.registerHistory(internal)
	internal.POST("/transfer", memberPost(a.service.Transfer))
}

func memberPost[Req, Resp any](fn func(context.Context, int64, Req) (*Resp, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req Req
		if err := c.ShouldBindJSON(&req); err != nil {
			httpx.Fail(c, constant.CodeBadRequest, "invalid request")
			return
		}
		data, err := fn(c.Request.Context(), c.GetInt64(constant.ContextUserID), req)
		accountResult(c, data, err)
	}
}

func accountResult(c *gin.Context, data any, err error) {
	switch {
	case err == nil:
		httpx.Success(c, data)
	case errors.Is(err, constant.ErrFundReviewed), errors.Is(err, constant.ErrFundConflict), errors.Is(err, constant.ErrTransferConflict), errors.Is(err, constant.ErrAccountNotOpened):
		httpx.Fail(c, constant.CodeConflict, err.Error())
	case errors.Is(err, constant.ErrAccountDisabled), errors.Is(err, constant.ErrFundingDisabled):
		httpx.Fail(c, constant.CodeForbidden, err.Error())
	case errors.Is(err, gorm.ErrRecordNotFound), errors.Is(err, constant.ErrAccountNotFound), errors.Is(err, constant.ErrAssetNotFound):
		httpx.Fail(c, constant.CodeNotFound, "account or asset not found")
	case errors.Is(err, constant.ErrAccountInsufficientBalance), errors.Is(err, constant.ErrAgreementRequired), errors.Is(err, constant.ErrInvalidFundRequest), errors.Is(err, constant.ErrInvalidNumber), errors.Is(err, constant.ErrInvalidTransfer), errors.Is(err, constant.ErrTransferLimit):
		httpx.Fail(c, constant.CodeBadRequest, err.Error())
	case errors.Is(err, constant.ErrTransferMarkUnavailable):
		httpx.Fail(c, constant.CodeUnavailable, err.Error())
	default:
		httpx.Fail(c, constant.CodeServerError, "account operation failed")
	}
}
