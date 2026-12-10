package market

import "github.com/gin-gonic/gin"

type Api struct {
	service *Service

}

func (a *Api) RegisterRoutes(r *gin.Engine) {
	public := r.Group("/api/v1/market")
	public.GET()
} 

func (a *Api) 