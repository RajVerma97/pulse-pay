package payouts

import "github.com/gin-gonic/gin"

func RegisterRoutes(r gin.IRouter, h *Handler) {
	r.POST("/tenants/:id/payout-batches", h.Upload)
	r.GET("/tenants/:id/payout-batches/:batchId", h.Progress)
	r.GET("/tenants/:id/payout-batches/:batchId/errors", h.ErrorReport)
	r.GET("/tenants/:id/payouts", h.List)
}
