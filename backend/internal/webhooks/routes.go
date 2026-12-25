package webhooks

import "github.com/gin-gonic/gin"

func RegisterRoutes(r gin.IRouter, h *Handler, m *Mock) {
	r.GET("/tenants/:id/webhook-events", h.List)
	r.POST("/tenants/:id/webhook-events/:eventId/replay", h.Replay)
	r.POST("/mock-webhook/:tenantId", m.Receive)
	r.GET("/mock-webhook/:tenantId/mode", m.GetMode)
	r.PUT("/mock-webhook/:tenantId/mode", m.SetMode)
}
