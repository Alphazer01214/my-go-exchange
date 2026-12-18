package app

import (
	"context"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/httpx"
	// "my-go-exchange/internal/platform/registry"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/gin-gonic/gin"
)

// Run HTTP server for a service
func Run(cfg *config.Config, r *gin.Engine) error{
	// instance := registry.NewInstance(cfg.Name, cfg.Host, cfg.Port)
	server := &http.Server{
		Addr:    cfg.Host + ":" + cfg.Port,
		Handler: r,
		// ReaderHeaderTimeout: 5 * 60,
	}

	errCh := make(chan error, 1)
	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()
	q := make(chan os.Signal, 1)
	signal.Notify(q, os.Interrupt)
	select {
	case err := <-errCh:
		return err
	case <-q:
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return server.Shutdown(ctx)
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
