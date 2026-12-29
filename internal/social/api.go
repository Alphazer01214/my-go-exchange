package social

import (
	"errors"
	"net/http"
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

func (a *Api) RegisterRoutes(r *gin.Engine) {
	public := r.Group(constant.APIPrefix)
	public.GET("/posts", a.listPosts)
	public.GET("/posts/:id", readID, a.getPost)
	public.GET("/posts/:id/comments", readID, a.listComments)
	public.GET("/comments/:id/replies", readID, a.listReplies)

	user := public.Group("", httpx.Auth(a.cfg.JWTConfig.Secret), httpx.RequireRole(constant.RoleUser), func(c *gin.Context) {
		if c.GetInt64(constant.ContextUserID) <= 0 {
			httpx.Fail(c, constant.CodeUnauthorized, "invalid member")
			c.Abort()
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, constant.SocialMaxBodyBytes)
	})
	user.POST("/posts", a.createPost)
	user.POST("/posts/:id/comments", readID, a.createComment)
	user.PUT("/posts/:id/like", readID, a.setInteraction(constant.InteractionPostLike))
	user.PUT("/posts/:id/favorite", readID, a.setInteraction(constant.InteractionFavorite))
	user.PUT("/comments/:id/like", readID, a.setInteraction(constant.InteractionCommentLike))
	user.GET("/favorites", a.listFavorites)
	user.GET("/notifications", a.listNotifications)
	user.PUT("/notifications/:id/read", readID, a.readNotification)
	user.GET("/messages/:id", readID, a.listMessages)
	user.POST("/messages/:id", readID, a.sendMessage)
	user.PUT("/messages/:id/read", readID, a.readMessage)
}

func readID(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.Fail(c, constant.CodeBadRequest, "invalid id")
		c.Abort()
		return
	}
	c.Set("id", id)
}

func respond(c *gin.Context, data any, err error) {
	switch {
	case err == nil:
		httpx.Success(c, data)
	case errors.Is(err, errInvalid):
		httpx.Fail(c, constant.CodeBadRequest, err.Error())
	case errors.Is(err, gorm.ErrRecordNotFound):
		httpx.Fail(c, constant.CodeNotFound, "not found")
	default:
		_ = c.Error(err)
		httpx.Fail(c, constant.CodeServerError, "internal error")
	}
}

func (a *Api) listPosts(c *gin.Context) {
	page, size, ok := httpx.ParsePage(c)
	if !ok {
		respond(c, nil, errInvalid)
		return
	}
	posts, err := a.service.Posts(c.Query("symbol"), page, size)
	respond(c, posts, err)
}

func (a *Api) getPost(c *gin.Context) {
	post, err := a.service.GetPost(c.GetInt64("id"))
	respond(c, post, err)
}

func (a *Api) listComments(c *gin.Context) {
	page, size, ok := httpx.ParsePage(c)
	if !ok {
		respond(c, nil, errInvalid)
		return
	}
	switch c.DefaultQuery("sort", constant.SortTime) {
	case constant.SortTime:
		comments, err := a.service.GetPostCommentsByTime(c.GetInt64("id"), page, size)
		respond(c, comments, err)
	case constant.SortHot:
		comments, err := a.service.GetPostCommentsByHot(c.GetInt64("id"), page, size)
		respond(c, comments, err)
	default:
		respond(c, nil, errInvalid)
	}
}

func (a *Api) listReplies(c *gin.Context) {
	page, size, ok := httpx.ParsePage(c)
	if !ok {
		respond(c, nil, errInvalid)
		return
	}
	replies, err := a.service.GetCommentReplies(c.GetInt64("id"), page, size)
	respond(c, replies, err)
}

func (a *Api) createPost(c *gin.Context) {
	var req PostReq
	if c.ShouldBindJSON(&req) != nil {
		respond(c, nil, errInvalid)
		return
	}
	req.IP = c.ClientIP()
	post, err := a.service.Post(c.GetInt64(constant.ContextUserID), req)
	respond(c, post, err)
}

func (a *Api) createComment(c *gin.Context) {
	var req CommentReq
	if c.ShouldBindJSON(&req) != nil {
		respond(c, nil, errInvalid)
		return
	}
	req.PostID = c.GetInt64("id")
	req.IP = c.ClientIP()
	comment, err := a.service.Comment(c.GetInt64(constant.ContextUserID), req)
	respond(c, comment, err)
}

func (a *Api) setInteraction(kind string) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req InteractionReq
		if c.ShouldBindJSON(&req) != nil || req.Enabled == nil {
			respond(c, nil, errInvalid)
			return
		}
		err := a.service.SetInteraction(c.GetInt64(constant.ContextUserID), c.GetInt64("id"), kind, *req.Enabled)
		respond(c, nil, err)
	}
}

func (a *Api) listFavorites(c *gin.Context) {
	page, size, ok := httpx.ParsePage(c)
	if !ok {
		respond(c, nil, errInvalid)
		return
	}
	posts, err := a.service.Favorites(c.GetInt64(constant.ContextUserID), page, size)
	respond(c, posts, err)
}

func (a *Api) listNotifications(c *gin.Context) {
	page, size, ok := httpx.ParsePage(c)
	if !ok {
		respond(c, nil, errInvalid)
		return
	}
	items, err := a.service.Notifications(c.GetInt64(constant.ContextUserID), page, size)
	respond(c, items, err)
}

func (a *Api) readNotification(c *gin.Context) {
	err := a.service.MarkRead(c.GetInt64(constant.ContextUserID), c.GetInt64("id"), false)
	respond(c, nil, err)
}

func (a *Api) listMessages(c *gin.Context) {
	page, size, ok := httpx.ParsePage(c)
	if !ok {
		respond(c, nil, errInvalid)
		return
	}
	messages, err := a.service.Messages(c.GetInt64(constant.ContextUserID), c.GetInt64("id"), page, size)
	respond(c, messages, err)
}

func (a *Api) sendMessage(c *gin.Context) {
	var req MessageReq
	if c.ShouldBindJSON(&req) != nil {
		respond(c, nil, errInvalid)
		return
	}
	message, err := a.service.SendMessage(c.GetInt64(constant.ContextUserID), c.GetInt64("id"), req.Content)
	respond(c, message, err)
}

func (a *Api) readMessage(c *gin.Context) {
	err := a.service.MarkRead(c.GetInt64(constant.ContextUserID), c.GetInt64("id"), true)
	respond(c, nil, err)
}
