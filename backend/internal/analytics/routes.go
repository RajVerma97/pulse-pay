package analytics

import "github.com/gin-gonic/gin"

func RegisterRoutes(r gin.IRouter, h *Handler) {
	r.GET("/tenants/:id/analytics", h.Get)
}
