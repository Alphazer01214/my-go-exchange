package httpx

import "github.com/gin-gonic/gin"

func GetToken(c *gin.Context) string{
	header := c.Request.Header.Get("Authorization")
	if len(header) > 7 && header[:7] == "Bearer " {
		return header[7:]
	}
	return ""
}