package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/config"
	"github.com/hhhh-wang/starpage/internal/platform/database"
	"github.com/hhhh-wang/starpage/internal/platform/worker"
)

func main() {
	cfg := config.Load()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	if err := cfg.Validate(); err != nil {
		logger.Error("invalid production configuration", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cfg.DatabaseURL == "" || cfg.WorkerToken == "" {
		logger.Error("worker requires DATABASE_URL and WORKER_TOKEN")
		os.Exit(1)
	}
	store, err := database.OpenStateStore(ctx, cfg.DatabaseURL, cfg.DatabaseSchema)
	if err != nil {
		logger.Error("worker database unavailable", "error", err)
		os.Exit(1)
	}
	defer store.Close()
	hostname, _ := os.Hostname()
	runner := &worker.Runner{
		Store: store, APIURL: cfg.WorkerAPIURL, Token: cfg.WorkerToken,
		WorkerID: worker.NewWorkerID(hostname, os.Getpid()), Lease: 10 * time.Minute, Logger: logger,
	}
	logger.Info("worker started", "env", cfg.Environment, "workerId", runner.WorkerID, "api", cfg.WorkerAPIURL)
	if err := runner.Run(ctx, time.Second); err != nil && err != context.Canceled {
		logger.Error("worker stopped unexpectedly", "error", err)
		os.Exit(1)
	}
	logger.Info("worker stopped")
}
