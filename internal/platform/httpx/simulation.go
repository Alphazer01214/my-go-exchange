package httpx

import (
	"github.com/gin-gonic/gin"
	"my-go-exchange/internal/platform/auth"
	"strconv"
)

func Simulation(r *gin.Engine, prefix, secret string) *gin.RouterGroup {
	return r.Group(prefix, Auth(secret), RequireRole(auth.RoleUser), func(c *gin.Context) {
		for _, key := range []string{"is_sim", "is_simulation"} {
			if value, ok := c.GetQuery(key); ok && value != "true" && value != "1" {
				Fail(c, 400, "simulation only")
				c.Abort()
				return
			}
		}
		if id, ok := c.GetQuery("member_id"); ok && id != strconv.FormatInt(c.GetInt64("user_id"), 10) {
			Fail(c, 403, "only your own records are available")
			c.Abort()
		}
	})
}

func Page(c *gin.Context) (int, int, bool) {
	p, e1 := strconv.Atoi(c.DefaultQuery("page", "1"))
	n, e2 := strconv.Atoi(c.DefaultQuery("size", "20"))
	if e1 != nil || e2 != nil || p < 1 || p > 1000000 || n < 1 || n > 100 {
		Fail(c, 400, "invalid pagination")
		return 0, 0, false
	}
	return p, n, true
}
