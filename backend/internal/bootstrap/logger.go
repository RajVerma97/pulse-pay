package bootstrap

import (
	"github.com/RajVerma97/pulse-pay/internal/config"
	"github.com/RajVerma97/pulse-pay/internal/logger"
)

func initLogger(cfg config.Config) error {
	return logger.Init(cfg.Environment, cfg.Logger.LogLevel, cfg.Logger.Format)
}
