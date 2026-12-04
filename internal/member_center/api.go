package member_center

import (
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/httpx"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	cfg *config.Config
	svc *Service
}

func (h *Handler) RegisterRoutes(e *gin.Engine) {
	e.POST("/member/register", h.register)
	e.POST("/member/login", h.login)
	// authed := e.Group("/member")
	// {

	// }

}

func (h *Handler) register(c *gin.Context) {
	var req RegisterReq
	if err := c.ShouldBindJSON(req); err != nil {
		httpx.Fail(c, httpx.CodeBadRequest, "invalid request")
		return
	}
	member, token, err := h.svc.Register(req)
	if err != nil {
		httpx.Fail(c, httpx.CodeBadRequest, err.Error())
		return
	}
	httpx.Success(c, gin.H{
		"member": member,
		"token":  token,
	})
}

func (h *Handler) login(c *gin.Context) {
	var req LoginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.CodeBadRequest, "invalid request")
		return
	}
	ip := c.ClientIP()
	ua := c.Request.UserAgent()
	member, token, err := h.svc.Login(req, ip, ua)
	if err != nil {
		httpx.Fail(c, httpx.CodeBadRequest, err.Error())
		return
	}
	httpx.Success(c, gin.H{
		"member": member,
		"token":  token,
	})
}
