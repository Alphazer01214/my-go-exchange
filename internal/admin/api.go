package admin

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/httpx"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type Api struct {
	service *Service
	secret  string
	logins  chan struct{}
}

func NewApi(s *Service, secret string) *Api {
	if len(secret) < constant.AdminMinSecretBytes {
		panic("invalid admin signing secret")
	}
	return &Api{service: s, secret: secret, logins: make(chan struct{}, constant.AdminLoginConcurrency)}
}

func (a *Api) RegisterRoutes(r *gin.Engine) {
	for _, prefix := range []string{constant.APIPrefix + "/admin", "/admin"} {
		g := r.Group(prefix, func(c *gin.Context) { c.Header("Cache-Control", "no-store") })
		g.POST("/login", a.login)
		g.Use(httpx.Auth(a.secret), httpx.RequireRole(constant.RoleAdmin), a.authorize)
		g.GET("/me", func(c *gin.Context) { httpx.Success(c, c.MustGet(constant.ContextAdmin)) })
		g.POST("/logout", func(c *gin.Context) {
			respond(c, nil, a.service.endSession(c.Request.Context(), c.GetInt64(constant.ContextAdminID), httpx.GetToken(c), nil))
		})
		g.POST("/password", a.password)
		g.GET("/dashboard", func(c *gin.Context) {
			data, err := a.service.Dashboard(c.Request.Context(), time.Now())
			respond(c, data, err)
		})
		g.GET("/members", list("members", a.service.Members))
		g.GET("/members/:id", a.member)
		g.GET("/members/:id/accounts", a.accounts)
		g.GET("/transactions", list("transactions", a.service.Transactions))
		g.GET("/transfers", list("transfers", a.service.Transfers))
		g.GET("/logs", list("logs", a.service.Logs))
		for path, kind := range map[string]string{"deposits": constant.TxTypeDeposit, "withdrawals": constant.TxTypeWithdraw} {
			base := "/" + path
			g.GET(base, list(path, func(ctx context.Context, f Filter) ([]entity.FundRequest, int64, error) {
				return a.service.Requests(ctx, kind, f)
			}))
			g.GET(base+"/:id", a.detail(kind))
			g.POST(base+"/:id/approve", a.review(kind, true))
			g.POST(base+"/:id/reject", a.review(kind, false))
		}
	}
}

func (a *Api) login(c *gin.Context) {
	select {
	case a.logins <- struct{}{}:
		defer func() { <-a.logins }()
	default:
		httpx.Fail(c, http.StatusTooManyRequests, "too many login requests")
		return
	}
	var req LoginReq
	if c.ShouldBindJSON(&req) != nil {
		respond(c, nil, constant.ErrAdminInput)
		return
	}
	data, err := a.service.Login(c.Request.Context(), a.secret, req)
	respond(c, data, err)
}

func (a *Api) authorize(c *gin.Context) {
	current, err := a.service.current(c.Request.Context(), c.GetInt64(constant.ContextAdminID), httpx.GetToken(c))
	if err != nil {
		respond(c, nil, err)
		c.Abort()
		return
	}
	c.Set(constant.ContextAdmin, current)
}

func (a *Api) password(c *gin.Context) {
	var change PasswordReq
	if c.ShouldBindJSON(&change) != nil {
		respond(c, nil, constant.ErrAdminInput)
		return
	}
	respond(c, nil, a.service.endSession(c.Request.Context(), c.GetInt64(constant.ContextAdminID), httpx.GetToken(c), &change))
}

func parseFilter(c *gin.Context) (Filter, bool) {
	p, n, ok := httpx.ParsePage(c)
	f := Filter{Page: p, Size: n, Asset: c.Query("asset"), Status: c.Query("status"), Search: strings.TrimSpace(c.Query("q")), Action: c.Query("action"), Type: c.Query("tx_type")}
	if !ok || len(f.Asset) > constant.MaxFundAssetBytes || len(f.Search) > constant.MaxEmailBytes {
		return f, false
	}
	for key, dst := range map[string]*int64{"member_id": &f.MemberID, "admin_id": &f.AdminID, "start": &f.Start, "end": &f.End} {
		if v, exists := c.GetQuery(key); exists {
			x, err := strconv.ParseInt(v, 10, 64)
			if err != nil || x < 0 || x == 0 && key != "start" || len(c.QueryArray(key)) != 1 {
				return f, false
			}
			*dst = x
		}
	}
	switch f.Status {
	case "", constant.FundStatusPending, constant.FundStatusCompleted, constant.FundStatusRejected, constant.FundStatusCancelled:
	default:
		return f, false
	}
	return f, f.End == 0 || f.End > f.Start
}

func list[T any](key string, fn func(context.Context, Filter) ([]T, int64, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		f, ok := parseFilter(c)
		if !ok {
			respond(c, nil, constant.ErrAdminInput)
			return
		}
		rows, n, err := fn(c.Request.Context(), f)
		respond(c, gin.H{key: rows, "total": n, "page": f.Page, "size": f.Size}, err)
	}
}

func (a *Api) member(c *gin.Context) {
	id, ok := httpx.PathID(c)
	if !ok {
		return
	}
	rows, _, err := a.service.Members(c.Request.Context(), Filter{Page: 1, Size: 1, MemberID: id})
	if err != nil {
		respond(c, nil, err)
		return
	}
	if len(rows) == 0 {
		respond(c, nil, gorm.ErrRecordNotFound)
		return
	}
	httpx.Success(c, rows[0])
}

func (a *Api) accounts(c *gin.Context) {
	id, ok := httpx.PathID(c)
	if !ok {
		return
	}
	rows, err := a.service.MemberAccounts(c.Request.Context(), id)
	respond(c, gin.H{"accounts": rows}, err)
}

func (a *Api) detail(kind string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := httpx.PathID(c)
		if !ok {
			return
		}
		r, err := a.service.Request(c.Request.Context(), kind, id)
		respond(c, r, err)
	}
}

func (a *Api) review(kind string, approve bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := httpx.PathID(c)
		if !ok {
			return
		}
		req := ReviewReq{Kind: kind}
		if c.Request.ContentLength != 0 && c.ShouldBindJSON(&req) != nil {
			respond(c, nil, constant.ErrAdminInput)
			return
		}
		r, err := a.service.review(c.Request.Context(), c.GetInt64(constant.ContextAdminID), id, approve, req, sessionHash(httpx.GetToken(c)))
		respond(c, r, err)
	}
}

func respond(c *gin.Context, data any, err error) {
	switch {
	case err == nil:
		httpx.Success(c, data)
	case errors.Is(err, constant.ErrAdminCredentials):
		httpx.Fail(c, constant.CodeUnauthorized, err.Error())
	case errors.Is(err, constant.ErrAdminUnavailable), errors.Is(err, constant.ErrFundingDisabled), errors.Is(err, constant.ErrAccountDisabled):
		httpx.Fail(c, constant.CodeForbidden, err.Error())
	case errors.Is(err, gorm.ErrRecordNotFound):
		httpx.Fail(c, constant.CodeNotFound, "record not found")
	case errors.Is(err, constant.ErrFundReviewed), errors.Is(err, constant.ErrAccountNotOpened):
		httpx.Fail(c, constant.CodeConflict, err.Error())
	case errors.Is(err, constant.ErrAdminInput), errors.Is(err, constant.ErrInvalidFundRequest), errors.Is(err, constant.ErrInvalidNumber):
		httpx.Fail(c, constant.CodeBadRequest, err.Error())
	default:
		httpx.Fail(c, constant.CodeServerError, "admin operation failed")
	}
}
