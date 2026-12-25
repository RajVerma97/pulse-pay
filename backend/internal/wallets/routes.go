package wallets

import "github.com/gin-gonic/gin"

func RegisterRoutes(r gin.IRouter, h *Handler) {
	r.POST("/transfers", h.CreateTransfer)
	r.GET("/balance/total", h.TotalBalance)
}
