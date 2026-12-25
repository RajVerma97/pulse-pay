package bootstrap

import (
	"github.com/RajVerma97/pulse-pay/internal/payouts"
	"github.com/RajVerma97/pulse-pay/internal/wallets"
)

// uploadDir is the volume shared by the api and worker containers.
const uploadDir = "/data/uploads"

type Handlers struct {
	Wallet *wallets.Handler
	Payout *payouts.Handler
}

func (a *App) initHandlers() Handlers {
	walletService := wallets.NewService(a.DB)
	payoutService := payouts.NewService(a.DB)

	return Handlers{
		Wallet: wallets.NewHandler(walletService),
		Payout: payouts.NewHandler(payoutService, uploadDir),
	}
}