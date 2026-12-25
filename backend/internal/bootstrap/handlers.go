package bootstrap

import (
	"github.com/RajVerma97/pulse-pay/internal/analytics"
	"github.com/RajVerma97/pulse-pay/internal/payouts"
	"github.com/RajVerma97/pulse-pay/internal/wallets"
	"github.com/RajVerma97/pulse-pay/internal/webhooks"
)

type Handlers struct {
	Wallet    *wallets.Handler
	Payout    *payouts.Handler
	Webhook   *webhooks.Handler
	Analytics *analytics.Handler
}

func (a *App) initHandlers() Handlers {
	walletService := wallets.NewService(a.DB)
	payoutService := payouts.NewService(a.DB)
	analyticsService := analytics.NewService(a.DB, a.Redis, a.Config.Redis.CacheTTL)

	return Handlers{
		Wallet:    wallets.NewHandler(walletService),
		Payout:    payouts.NewHandler(payoutService, a.Config.Server.UploadDir),
		Webhook:   webhooks.NewHandler(a.DB),
		Analytics: analytics.NewHandler(analyticsService),
	}
}
