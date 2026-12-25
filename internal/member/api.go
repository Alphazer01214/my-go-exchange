package member

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/auth"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/httpx"
	"time"
)

type Api struct {
	cfg *config.Config
	svc *Service
}

func NewApi(cfg *config.Config, svc *Service) *Api { return &Api{cfg, svc} }

func (a *Api) RegisterRoutes(e *gin.Engine) {
	for _, prefix := range []string{"/api/v1/member", "/member"} {
		r := e.Group(prefix)
		r.POST("/register", a.register)
		r.POST("/login", a.login)
		r.POST("/refresh", a.refresh)
		r.POST("/logout", a.logout)
		r.GET("/me", httpx.Auth(a.cfg.JWTConfig.Secret), httpx.RequireRole(auth.RoleUser), a.me)
	}
}

func (a *Api) register(c *gin.Context) {
	var req RegisterReq
	if c.ShouldBindJSON(&req) != nil {
		httpx.Fail(c, 400, "invalid request")
		return
	}
	m, token, err := a.svc.Register(req)
	var pg *pgconn.PgError
	switch {
	case err == nil:
		a.session(c, m, token)
	case errors.Is(err, ErrUsernameExists) || errors.Is(err, ErrEmailExists) || (errors.As(err, &pg) && pg.Code == "23505"):
		httpx.Fail(c, 409, "account already exists")
	case errors.Is(err, ErrPasswordTooShort) || errors.Is(err, ErrInvalidRegistration) || errors.Is(err, ErrInvalidEmail):
		httpx.Fail(c, 400, err.Error())
	default:
		httpx.Fail(c, 500, "registration failed")
	}
}

func (a *Api) login(c *gin.Context) {
	var req LoginReq
	if c.ShouldBindJSON(&req) != nil || req.Account == "" || req.Password == "" {
		httpx.Fail(c, 400, "invalid request")
		return
	}
	m, token, err := a.svc.Login(req, c.ClientIP(), c.Request.UserAgent())
	if errors.Is(err, gorm.ErrRecordNotFound) || errors.Is(err, ErrInvalidLogin) {
		httpx.Fail(c, 401, "invalid account or password")
		return
	}
	if err != nil {
		httpx.Fail(c, 500, "login failed")
		return
	}
	a.session(c, m, token)
}

func (a *Api) me(c *gin.Context) {
	var m entity.Member
	err := a.svc.db.First(&m, c.GetInt64("user_id")).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		httpx.Fail(c, 401, "member not found")
		return
	}
	if err != nil {
		httpx.Fail(c, 500, "member lookup failed")
		return
	}
	httpx.Success(c, m)
}

func digest(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (a *Api) newRefresh(tx *gorm.DB, id int64) (string, error) {
	raw := rand.Text()
	err := tx.Exec("INSERT INTO members.refresh_session (digest,member_id,expires_at) VALUES (?,?,?)", digest(raw), id, time.Now().UnixMilli()+a.cfg.JWTConfig.Expiration.RefreshMs).Error
	return raw, err
}

func (a *Api) session(c *gin.Context, m *entity.Member, token string) {
	raw, err := a.newRefresh(a.svc.db, m.ID)
	if err != nil {
		httpx.Fail(c, 500, "session creation failed")
		return
	}
	httpx.Success(c, gin.H{"member": m, "token": token, "refresh_token": raw, "expires_in_ms": a.cfg.JWTConfig.Expiration.AccessMs})
}

type refreshRequest struct {
	Token string `json:"refresh_token" binding:"required"`
}

func (a *Api) refresh(c *gin.Context) {
	var req refreshRequest
	if c.ShouldBindJSON(&req) != nil {
		httpx.Fail(c, 400, "missing refresh token")
		return
	}
	var token, next string
	err := a.svc.db.Transaction(func(tx *gorm.DB) error {
		var id int64
		res := tx.Raw("DELETE FROM members.refresh_session WHERE digest=? AND expires_at>? RETURNING member_id", digest(req.Token), time.Now().UnixMilli()).Scan(&id)
		if res.Error != nil {
			return res.Error
		}
		if id == 0 {
			return ErrInvalidLogin
		}
		var err error
		next, err = a.newRefresh(tx, id)
		if err != nil {
			return err
		}
		token, err = auth.GenerateToken(a.cfg.JWTConfig.Secret, id, auth.RoleUser, time.Duration(a.cfg.JWTConfig.Expiration.AccessMs)*time.Millisecond)
		return err
	})
	if errors.Is(err, ErrInvalidLogin) {
		httpx.Fail(c, 401, "invalid refresh token")
		return
	}
	if err != nil {
		httpx.Fail(c, 500, "refresh failed")
		return
	}
	httpx.Success(c, gin.H{"token": token, "refresh_token": next, "expires_in_ms": a.cfg.JWTConfig.Expiration.AccessMs})
}

func (a *Api) logout(c *gin.Context) {
	var req refreshRequest
	if c.ShouldBindJSON(&req) != nil {
		httpx.Fail(c, 400, "missing refresh token")
		return
	}
	if err := a.svc.db.Exec("DELETE FROM members.refresh_session WHERE digest=?", digest(req.Token)).Error; err != nil {
		httpx.Fail(c, 500, "logout failed")
		return
	}
	httpx.Success(c, nil)
}
