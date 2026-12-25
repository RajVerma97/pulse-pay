package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/RajVerma97/pulse-pay/internal/bootstrap"
	"github.com/RajVerma97/pulse-pay/internal/logger"
	"github.com/RajVerma97/pulse-pay/internal/metrics"
	"github.com/RajVerma97/pulse-pay/internal/payouts/ingest"
	"github.com/RajVerma97/pulse-pay/internal/payouts/settle"
	"github.com/RajVerma97/pulse-pay/internal/webhooks"
	"go.uber.org/zap"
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

	mux := http.NewServeMux()
	mux.Handle("/metrics", metrics.Handler())
	metricsSrv := &http.Server{
		Addr:              ":" + app.Config.Server.WorkerMetricsPort,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		logger.Info("starting worker metrics server", zap.String("port", app.Config.Server.WorkerMetricsPort))
		if err := metricsSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("worker metrics server failed", err)
		}
	}()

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

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := metricsSrv.Shutdown(shutdownCtx); err != nil {
		logger.Error("worker metrics server shutdown failed", err)
	}
	logger.Info("worker stopped")
}
