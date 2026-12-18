package market

import (
	"my-go-exchange/internal/platform/config"

	"github.com/gin-gonic/gin"
)

type Api struct {
	service *Service
	cfg *config.Config
	hub *Hub
}

func NewApi(service *Service, cfg *config.Config, hub *Hub) *Api {
	return &Api{
		service: service,
		cfg: cfg,
		hub: hub,
	}
}

func (a *Api) RegisterRoutes(r *gin.Engine) {
	public := r.Group("/api/v1/market")
	public.GET("/trades", a.trades)
	public.GET("/kline", a.kline)
} 

func (a *Api) trades(c *gin.Context) {

}

func (a *Api) kline(c *gin.Context) {}

func (a *Api) ticker(c *gin.Context) {
	
}
