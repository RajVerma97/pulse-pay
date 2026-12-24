package bootstrap

import "github.com/RajVerma97/pulse-pay/internal/wallets"

type Handlers struct {
	Wallet *wallets.Handler
}

func (a *App) initHandlers() Handlers {
	walletService := wallets.NewService(a.DB)

	return Handlers{
		Wallet: wallets.NewHandler(walletService),
	}
}