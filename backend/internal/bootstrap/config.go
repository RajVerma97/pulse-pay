package bootstrap

import "github.com/RajVerma97/pulse-pay/internal/config"

func (a *App) initConfig() {
	a.Config = config.Load()
}
