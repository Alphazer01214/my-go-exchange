package social

import (
	"errors"
	"my-go-exchange/internal/platform/auth"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/httpx"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type Api struct {
	service *Service
	cfg *config.Config
	secret  string
}

func NewApi(cfg *config.Config, s *Service) *Api {
	return &Api{service: s, secret: cfg.JWTConfig.Secret}
}

type request struct {
	*gin.Context
	user, id   int64
	page, size int
}

func handle(fn func(request) (any, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		r := request{Context: c, user: c.GetInt64("user_id")}
		if raw, ok := c.Params.Get("id"); ok {
			id, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || id <= 0 {
				httpx.Fail(c, 400, "invalid id")
				return
			}
			r.id = id
		}
		r.page, _ = strconv.Atoi(c.DefaultQuery("page", "1"))
		r.size, _ = strconv.Atoi(c.DefaultQuery("size", "20"))
		data, err := fn(r)
		switch {
		case err == nil:
			httpx.Success(c, data)
		case errors.Is(err, errInvalid):
			httpx.Fail(c, 400, err.Error())
		case errors.Is(err, gorm.ErrRecordNotFound):
			httpx.Fail(c, 404, "not found")
		default:
			_ = c.Error(err)
			httpx.Fail(c, 500, "internal error")
		}
	}
}

func (a *Api) RegisterRoutes(engine *gin.Engine) {
	s := a.service
	public := engine.Group("/api/v1")
	public.GET("/posts", handle(func(r request) (any, error) { return s.Posts(r.Query("symbol"), r.page, r.size) }))
	public.GET("/posts/:id", handle(func(r request) (any, error) { return s.GetPost(r.id) }))
	public.GET("/posts/:id/comments", handle(func(r request) (any, error) {
		switch r.DefaultQuery("sort", "time") {
		case "time":
			return s.GetPostCommentsByTime(r.id, r.page, r.size)
		case "hot":
			return s.GetPostCommentsByHot(r.id, r.page, r.size)
		default:
			return nil, errInvalid
		}
	}))
	public.GET("/comments/:id/replies", handle(func(r request) (any, error) { return s.GetCommentReplies(r.id, r.page, r.size) }))

	user := public.Group("", httpx.Auth(a.secret), httpx.RequireRole(auth.RoleUser), func(c *gin.Context) {
		if c.GetInt64("user_id") <= 0 {
			httpx.Fail(c, 401, "invalid member")
			c.Abort()
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 256<<10)
	})
	user.POST("/posts", handle(func(r request) (any, error) {
		var req PostReq
		if r.ShouldBindJSON(&req) != nil {
			return nil, errInvalid
		}
		req.IP = r.ClientIP()
		return s.Post(r.user, req)
	}))
	user.POST("/posts/:id/comments", handle(func(r request) (any, error) {
		var req CommentReq
		if r.ShouldBindJSON(&req) != nil {
			return nil, errInvalid
		}
		req.PostID = r.id
		req.IP = r.ClientIP()
		return s.Comment(r.user, req)
	}))
	for path, kind := range map[string]string{"/posts/:id/like": "post_like", "/posts/:id/favorite": "favorite", "/comments/:id/like": "comment_like"} {
		user.PUT(path, handle(func(r request) (any, error) {
			var req struct {
				Enabled *bool `json:"enabled"`
			}
			if r.ShouldBindJSON(&req) != nil || req.Enabled == nil {
				return nil, errInvalid
			}
			return nil, s.SetInteraction(r.user, r.id, kind, *req.Enabled)
		}))
	}
	user.GET("/favorites", handle(func(r request) (any, error) { return s.Favorites(r.user, r.page, r.size) }))
	user.GET("/notifications", handle(func(r request) (any, error) { return s.Notifications(r.user, r.page, r.size) }))
	user.PUT("/notifications/:id/read", handle(func(r request) (any, error) { return nil, s.MarkRead(r.user, r.id, false) }))
	user.GET("/messages/:id", handle(func(r request) (any, error) { return s.Messages(r.user, r.id, r.page, r.size) }))
	user.POST("/messages/:id", handle(func(r request) (any, error) {
		var req struct {
			Content string `json:"content"`
		}
		if r.ShouldBindJSON(&req) != nil {
			return nil, errInvalid
		}
		return s.SendMessage(r.user, r.id, req.Content)
	}))
	user.PUT("/messages/:id/read", handle(func(r request) (any, error) { return nil, s.MarkRead(r.user, r.id, true) }))
}

func (a *Api) createPost(c *gin.Context) {
	ip := c.ClientIP()
	var req PostReq
	if c.ShouldBindJSON(&req) != nil {
		httpx.Fail(c, 400, "invalid parameters")
		return
	}
	req.IP = ip

	token := httpx.GetToken(c)
	claim, err := auth.ParseToken(token, a.cfg.JWTConfig.Secret)
	if err != nil {
		httpx.Fail(c, 0, "post failed")
		return
	}
	post, err := a.service.Post(claim.Subject, req)
	if err != nil {
		httpx.Fail(c, 0, "post failed")
		return
	}
	httpx.Success(c, post)
}

func (a *Api) updatePost(c *gin.Context) {
	ip := c.ClientIP()
	var req UpdatePostReq
	if c.ShouldBindJSON(&req) != nil {
		httpx.Fail(c, 400, "invalid parameters")
		return
	}
	req.IP = ip
	
	token := httpx.GetToken(c)
	claim, err := auth.ParseToken(token, a.cfg.JWTConfig.Secret)
	if err != nil {
		httpx.Fail(c, 0, "update post failed")
		return
	}
	post, err := a.service.UpdatePost(claim.Subject, req)
	if err != nil {
		httpx.Fail(c, 0, "update post failed")
		return
	}
	httpx.Success(c, post)
}

func (a *Api) comment(c *gin.Context) {

}