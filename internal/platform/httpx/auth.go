package httpx

import (
	"strings"

	"my-go-exchange/internal/constant"

	"github.com/gin-gonic/gin"
)

func GetToken(c *gin.Context) string {
	token, ok := strings.CutPrefix(c.GetHeader(constant.AuthorizationHeader), constant.BearerPrefix)
	if !ok {
		return ""
	}
	return token
}
