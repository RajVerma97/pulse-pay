package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"

	"github.com/RajVerma97/pulse-pay/internal/bootstrap"
	"github.com/RajVerma97/pulse-pay/internal/logger"
	"github.com/RajVerma97/pulse-pay/internal/payouts"
)

func main() {
	app, err := bootstrap.New(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	defer app.Close()

	// ctx is cancelled on Ctrl+C or docker stop
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger.Info("starting worker")
	payouts.NewProcessor(app.DB).Run(ctx) // blocks until ctx is cancelled
	logger.Info("worker stopped")
}