package httpx

// httpx 统一响应、鉴权中间件、CORS

import (
	"fmt"
	"my-go-exchange/internal/platform/auth"
	"net/http"

	"github.com/gin-gonic/gin"
)

type Result struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data"`
}

const (
	CodeSuccess      = 0
	CodeBadRequest   = 400
	CodeUnauthorized = 401
	CodeForbidden    = 403
	CodeServerError  = 500
)

func Success(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, Result{
		Code:    CodeSuccess,
		Message: "success",
		Data:    data,
	})
}

func Fail(c *gin.Context, code int, message string) {
	c.JSON(http.StatusOK, Result{
		Code:    code,
		Message: message,
		Data:    nil,
	})
}

func FailWithDetail(c *gin.Context, code int, message string, detail interface{}) {
	c.JSON(http.StatusOK, Result{
		Code:    code,
		Message: message,
		Data:    detail,
	})
}

// Auth 通过 secret 认证
func Auth(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if len(header) <= 7 || header[:7] != "Bearer " {
			Fail(c, CodeUnauthorized, "invalid Authorization header")
			c.Abort()
			return
		}
		claim, err := auth.ParseToken(header[7:], secret)
		if err != nil {
			Fail(c, CodeServerError, "login ")
			c.Abort()
			return
		}
		if claim.Role == auth.RoleAdmin {
			c.Set("admin_id", claim.Subject)
		} else {
			c.Set("user_id", claim.Subject)
		}
		c.Set("role", claim.Role)
		c.Next()

	}
}

// RequireRole 角色权限控制
func RequireRole(roles ...string) gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(roles))
	for _, role := range roles {
		allowed[role] = struct{}{}
	}
	return func(c *gin.Context) {
		role, _ := c.Get("role")
		if _, ok := allowed[role.(string)]; !ok {
			Fail(c, CodeUnauthorized, fmt.Sprintf("role %s is not allowed", role))
			c.Abort()
			return
		}
		c.Next()
	}
}

// CORS 跨域中间件
func CORS() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Credentials", "true")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization, accept, origin, Cache-Control, X-Requested-With")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS, GET, PUT")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}

		c.Next()
	}
}
