package main

import (
	"context"
	"log"
	"os/signal"
	"sync"
	"syscall"

	"github.com/RajVerma97/pulse-pay/internal/bootstrap"
	"github.com/RajVerma97/pulse-pay/internal/logger"
	"github.com/RajVerma97/pulse-pay/internal/payouts/ingest"
	"github.com/RajVerma97/pulse-pay/internal/payouts/settle"
	"github.com/RajVerma97/pulse-pay/internal/webhooks"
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
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		settle.NewSettler(app.DB).Run(ctx)
	}()
	go func() {
		defer wg.Done()
		webhooks.NewSender(app.DB).Run(ctx)
	}()
	ingest.NewProcessor(app.DB).Run(ctx)
	wg.Wait()
	logger.Info("worker stopped")
}