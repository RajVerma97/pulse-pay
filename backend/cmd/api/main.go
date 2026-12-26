package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"

	"github.com/RajVerma97/pulse-pay/internal/bootstrap"
	"github.com/RajVerma97/pulse-pay/internal/logger"
	"github.com/RajVerma97/pulse-pay/internal/server"
	"go.uber.org/zap"
)

func main() {
	// Set up logger, config and database
	app, err := bootstrap.New(context.Background())
	if err != nil {
		log.Fatal(err) // our logger may not be ready yet
	}
	defer app.Close()

	// Build the HTTP server with all routes
	srv := server.New(app.Router(), app.Config.Server)

	// ctx is cancelled on Ctrl+C or docker stop
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Run the server in the background so main can wait for a signal
	go func() {
		logger.Info("starting server", zap.String("port", app.Config.Server.Port))
		if err := server.Start(srv); err != nil {
			logger.Fatal("server failed", zap.Error(err))
		}
	}()

	<-ctx.Done() // block until a shutdown signal arrives
	logger.Info("shutting down")

	// Let in-progress requests finish, up to the timeout
	if err := server.Stop(srv, app.Config.Server.ShutdownTimeout); err != nil {
		logger.Error("shutdown failed", err)
		return
	}
	logger.Info("server stopped")
}
