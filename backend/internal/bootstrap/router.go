package bootstrap

import (
	"context"
	"net/http"
	"time"

	"github.com/RajVerma97/pulse-pay/internal/helpers"
	"github.com/RajVerma97/pulse-pay/internal/logger"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func (a *App) Router() *gin.Engine {
	if helpers.GetEnv("APP_ENV", "production") == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.New()
	router.Use(gin.Recovery(), requestLogger())
	router.GET("/health", a.health)
	return router
}

func requestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next() // run the handler
		logger.Info("request",
			zap.String("method", c.Request.Method),
			zap.String("path", c.Request.URL.Path),
			zap.Int("status", c.Writer.Status()),
			zap.Duration("duration", time.Since(start)),
		)
	}
}

func (a *App) health(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()

	if err := a.DB.Ping(ctx); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"postgres": "down"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
