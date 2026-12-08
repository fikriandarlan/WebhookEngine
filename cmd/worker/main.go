package main

import (
"context"
"log/slog"
"os"
"os/signal"
"syscall"

"github.com/fikriandarlan/webhook-engine/config"
"github.com/fikriandarlan/webhook-engine/internal/repository/postgres"
"github.com/fikriandarlan/webhook-engine/internal/usecase"
"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

cfg, err := config.Load()
if err != nil {
logger.Error("failed to load config", "error", err)
os.Exit(1)
}

ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
defer stop()

pool, err := pgxpool.New(ctx, cfg.DBURL)
if err != nil {
logger.Error("failed to connect to postgres", "error", err)
os.Exit(1)
}
defer pool.Close()

if err := pool.Ping(ctx); err != nil {
logger.Error("postgres ping failed", "error", err)
os.Exit(1)
}

deliveryRepo := postgres.NewDeliveryRepo(pool)
dispatcher := usecase.NewDispatcherUsecase(
deliveryRepo,
cfg.HTTPClientTimeout,
cfg.WorkerConcurrency,
cfg.WorkerPollInterval,
logger,
)

// Memblokir hingga menerima Ctrl+C / SIGTERM dan melakukan draining worker
dispatcher.Start(ctx)
}