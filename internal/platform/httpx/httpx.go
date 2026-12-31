package httpx

// httpx 统一响应、鉴权中间件、CORS

import (
	"fmt"
	"net/http"
	"strconv"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/platform/auth"

	"github.com/gin-gonic/gin"
)

type Result struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data"`
}

func Success(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, Result{
		Code:    constant.CodeSuccess,
		Message: "success",
		Data:    data,
	})
}

func Fail(c *gin.Context, code int, message string) {
	FailWithDetail(c, code, message, nil)
}

func FailWithDetail(c *gin.Context, code int, message string, detail interface{}) {
	if code < constant.CodeBadRequest || code > constant.MaxErrorStatus {
		code = constant.CodeServerError
	}
	c.JSON(code, Result{
		Code:    code,
		Message: message,
		Data:    detail,
	})
}

// Auth 通过 secret 认证
func Auth(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := GetToken(c)
		if token == "" {
			Fail(c, constant.CodeUnauthorized, "invalid Authorization header")
			c.Abort()
			return
		}
		claim, err := auth.ParseToken(token, secret)
		if err != nil {
			Fail(c, constant.CodeUnauthorized, "invalid or expired token")
			c.Abort()
			return
		}
		if claim.Role == constant.RoleAdmin {
			c.Set(constant.ContextAdminID, claim.Subject)
		} else {
			c.Set(constant.ContextUserID, claim.Subject)
		}
		c.Set(constant.ContextRole, claim.Role)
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
		role := c.GetString(constant.ContextRole)
		if _, ok := allowed[role]; !ok {
			Fail(c, constant.CodeForbidden, fmt.Sprintf("role %s is not allowed", role))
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
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization, accept, origin, Cache-Control, X-Requested-With")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS, GET, PUT")

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}

func ParsePage(c *gin.Context) (int, int, bool) {
	p, e1 := strconv.Atoi(c.DefaultQuery("page", constant.DefaultPage))
	n, e2 := strconv.Atoi(c.DefaultQuery("size", constant.DefaultPageSize))
	if e1 != nil || e2 != nil || p < 1 || p > constant.MaxPage || n < 1 || n > constant.MaxPageSize {
		return 0, 0, false
	}
	return p, n, true
}

func PathID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		Fail(c, constant.CodeBadRequest, "invalid id")
		return 0, false
	}
	return id, true
}
