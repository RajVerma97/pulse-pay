package bootstrap

import (
	"github.com/RajVerma97/pulse-pay/internal/helpers"
	"github.com/RajVerma97/pulse-pay/internal/logger"
)

func initLogger() error {
	return logger.Init(helpers.GetEnv("APP_ENV", "production"))
}
