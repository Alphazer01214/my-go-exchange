package app

import (
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/httpx"

	"github.com/gin-gonic/gin"
)

func Run(cfg *config.Config, r *gin.Engine) {

}

// NewRouter create a router for a service, env == "dev" or "release"
func NewRouter(env string) *gin.Engine {
	if env != "dev" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Recovery(), httpx.CORS())
	r.GET("/health", func(c *gin.Context) {
		httpx.Success(c, gin.H{
			"status": "ok",
		})
	})
	return r
}
