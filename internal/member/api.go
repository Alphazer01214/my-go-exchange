package member

import (
	"errors"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/httpx"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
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
	for _, prefix := range []string{constant.APIPrefix + "/member", "/member"} {
		g := r.Group(prefix)
		g.POST("/register", a.register)
		g.POST("/login", a.login)
		g.POST("/refresh", a.refresh)
		g.POST("/logout", a.logout)
		g.GET("/me", httpx.Auth(a.cfg.JWTConfig.Secret), httpx.RequireRole(constant.RoleUser), a.me)
	}
}

func (a *Api) register(c *gin.Context) {
	var req RegisterReq
	if c.ShouldBindJSON(&req) != nil {
		httpx.Fail(c, constant.CodeBadRequest, "invalid request")
		return
	}
	m, token, err := a.service.Register(req)
	var pg *pgconn.PgError
	switch {
	case err == nil:
		a.session(c, m, token)
	case errors.Is(err, ErrUsernameExists) || errors.Is(err, ErrEmailExists) || (errors.As(err, &pg) && pg.Code == constant.PostgresUniqueViolation):
		httpx.Fail(c, constant.CodeConflict, "account already exists")
	case errors.Is(err, ErrPasswordTooShort) || errors.Is(err, ErrInvalidRegistration) || errors.Is(err, ErrInvalidEmail):
		httpx.Fail(c, constant.CodeBadRequest, err.Error())
	default:
		httpx.Fail(c, constant.CodeServerError, "registration failed")
	}
}

func (a *Api) login(c *gin.Context) {
	var req LoginReq
	if c.ShouldBindJSON(&req) != nil || req.Account == "" || req.Password == "" {
		httpx.Fail(c, constant.CodeBadRequest, "invalid request")
		return
	}
	m, token, err := a.service.Login(req, c.ClientIP(), c.Request.UserAgent())
	if errors.Is(err, gorm.ErrRecordNotFound) || errors.Is(err, ErrInvalidLogin) {
		httpx.Fail(c, constant.CodeUnauthorized, "invalid account or password")
		return
	}
	if err != nil {
		httpx.Fail(c, constant.CodeServerError, "login failed")
		return
	}
	a.session(c, m, token)
}

func (a *Api) me(c *gin.Context) {
	m, err := a.service.GetMember(c.GetInt64(constant.ContextUserID))
	if errors.Is(err, gorm.ErrRecordNotFound) {
		httpx.Fail(c, constant.CodeUnauthorized, "member not found")
		return
	}
	if err != nil {
		httpx.Fail(c, constant.CodeServerError, "member lookup failed")
		return
	}
	httpx.Success(c, m)
}

func (a *Api) session(c *gin.Context, m *entity.Member, token string) {
	raw, err := a.service.CreateRefreshToken(m.ID)
	if err != nil {
		httpx.Fail(c, constant.CodeServerError, "session creation failed")
		return
	}
	httpx.Success(c, gin.H{"member": m, "token": token, "refresh_token": raw, "expires_in_ms": a.cfg.JWTConfig.Expiration.AccessMs})
}

func (a *Api) refresh(c *gin.Context) {
	var req RefreshReq
	if c.ShouldBindJSON(&req) != nil {
		httpx.Fail(c, constant.CodeBadRequest, "missing refresh token")
		return
	}
	token, next, err := a.service.Refresh(req.Token)
	if errors.Is(err, ErrInvalidLogin) {
		httpx.Fail(c, constant.CodeUnauthorized, "invalid refresh token")
		return
	}
	if err != nil {
		httpx.Fail(c, constant.CodeServerError, "refresh failed")
		return
	}
	httpx.Success(c, gin.H{"token": token, "refresh_token": next, "expires_in_ms": a.cfg.JWTConfig.Expiration.AccessMs})
}

func (a *Api) logout(c *gin.Context) {
	var req RefreshReq
	if c.ShouldBindJSON(&req) != nil {
		httpx.Fail(c, constant.CodeBadRequest, "missing refresh token")
		return
	}
	if err := a.service.Logout(req.Token); err != nil {
		httpx.Fail(c, constant.CodeServerError, "logout failed")
		return
	}
	httpx.Success(c, nil)
}
