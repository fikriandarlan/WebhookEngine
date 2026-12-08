package main

import (
"context"
"errors"
"log/slog"
"net/http"
"os"
"os/signal"
"syscall"
"time"

"github.com/fikriandarlan/webhook-engine/config"
deliveryhttp "github.com/fikriandarlan/webhook-engine/internal/delivery/http"
"github.com/fikriandarlan/webhook-engine/internal/delivery/http/handler"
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

// Dependency Injection: Repository -> Usecase -> Handler -> Router
endpointRepo := postgres.NewEndpointRepo(pool)
eventRepo := postgres.NewEventRepo(pool)
deliveryRepo := postgres.NewDeliveryRepo(pool)

endpointUC := usecase.NewEndpointUsecase(endpointRepo)
eventUC := usecase.NewEventUsecase(eventRepo, endpointRepo, deliveryRepo)

endpointHandler := handler.NewEndpointHandler(endpointUC)
eventHandler := handler.NewEventHandler(eventUC)

router := deliveryhttp.NewRouter(endpointHandler, eventHandler, logger)

srv := &http.Server{
Addr:         ":" + cfg.AppPort,
Handler:      router,
ReadTimeout:  10 * time.Second,
WriteTimeout: 15 * time.Second,
IdleTimeout:  60 * time.Second,
}

go func() {
logger.Info("webhook API server listening", "port", cfg.AppPort)
if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
logger.Error("server error", "error", err)
stop()
}
}()

<-ctx.Done()
logger.Info("shutting down API server gracefully...")

shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
defer cancel()

if err := srv.Shutdown(shutdownCtx); err != nil {
logger.Error("forced server shutdown", "error", err)
}
logger.Info("API server stopped")
}