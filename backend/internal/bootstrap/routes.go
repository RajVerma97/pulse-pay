package bootstrap

import (
	"github.com/RajVerma97/pulse-pay/internal/analytics"
	"github.com/RajVerma97/pulse-pay/internal/metrics"
	"github.com/RajVerma97/pulse-pay/internal/payouts"
	"github.com/RajVerma97/pulse-pay/internal/wallets"
	"github.com/RajVerma97/pulse-pay/internal/webhooks"
	"github.com/gin-gonic/gin"
)

func (a *App) registerRoutes(router *gin.Engine) {
	handlers := a.initHandlers()

	router.GET("/health", a.health)
	router.GET("/metrics", gin.WrapH(metrics.Handler()))
	wallets.RegisterRoutes(router, handlers.Wallet)
	payouts.RegisterRoutes(router, handlers.Payout)
	webhooks.RegisterRoutes(router, handlers.Webhook, webhooks.NewMock(a.DB))
	analytics.RegisterRoutes(router, handlers.Analytics)
}
