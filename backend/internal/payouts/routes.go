package payouts

import "github.com/gin-gonic/gin"

func RegisterRoutes(r gin.IRouter, h *Handler) {
	r.POST("/tenants/:id/payout-batches", h.Upload)
}