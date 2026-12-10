package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/devansh/internpilot/internal/application"
	"github.com/devansh/internpilot/internal/config"
	"github.com/devansh/internpilot/internal/domain"
	"github.com/devansh/internpilot/internal/platform"
	"github.com/devansh/internpilot/internal/tasks"
	"github.com/hibiken/asynq"
)

// StoreOpener opens a domain.Store from DATABASE_URL and returns an optional cleanup function.
var StoreOpener func(ctx context.Context, databaseURL string) (domain.Store, func(), error)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		os.Exit(1)
	}
	logger := platform.NewLogger(cfg.LogLevel, cfg.AppEnv)
	logger.Info("starting internpilot worker", "config", cfg)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if StoreOpener == nil {
		logger.Error("store implementation is not wired; cannot start worker without domain.Store")
		os.Exit(1)
	}
	store, closeStore, err := StoreOpener(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("failed to initialize store", "error", err)
		os.Exit(1)
	}
	if closeStore != nil {
		defer closeStore()
	}

	enqueuer := tasks.NewAsynqEnqueuer(cfg)
	defer enqueuer.Close()

	browserClient := platform.NewBrowserHTTPClient(cfg)

	if err := RunWorker(ctx, cfg, logger, store, enqueuer, browserClient); err != nil {
		logger.Error("worker exited with error", "error", err)
		os.Exit(1)
	}
	logger.Info("internpilot worker stopped cleanly")
}

// RunWorker starts the Asynq worker server and gracefully stops it when ctx is cancelled.
func RunWorker(
	ctx context.Context,
	cfg config.Config,
	logger *slog.Logger,
	store domain.Store,
	enqueuer domain.TaskEnqueuer,
	browserExecutor domain.BrowserExecutor,
) error {
	appSvc := application.NewService(store, enqueuer)
	mux := tasks.NewWorkerMux(tasks.WorkerDeps{
		Logger:          logger,
		Store:           store,
		Enqueuer:        enqueuer,
		AppService:      appSvc,
		BrowserExecutor: browserExecutor,
	})

	srv := asynq.NewServer(
		asynq.RedisClientOpt{
			Addr:     cfg.RedisAddr,
			Password: cfg.RedisPassword,
			DB:       cfg.RedisDB,
		},
		asynq.Config{
			Concurrency: cfg.WorkerConcurrency,
			Queues:      tasks.QueueWeights(),
		},
	)

	if err := srv.Start(mux); err != nil {
		return fmt.Errorf("start asynq worker: %w", err)
	}
	logger.Info("asynq worker started", "concurrency", cfg.WorkerConcurrency)

	<-ctx.Done()
	logger.Info("shutting down asynq worker")
	srv.Shutdown()
	return nil
}
