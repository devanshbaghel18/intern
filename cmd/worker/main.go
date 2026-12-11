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
	"github.com/devansh/internpilot/internal/discovery"
	"github.com/devansh/internpilot/internal/discovery/adapters"
	"github.com/devansh/internpilot/internal/domain"
	"github.com/devansh/internpilot/internal/evaluation"
	"github.com/devansh/internpilot/internal/platform"
	"github.com/devansh/internpilot/internal/preparation"
	"github.com/devansh/internpilot/internal/storage"
	"github.com/devansh/internpilot/internal/store"
	"github.com/devansh/internpilot/internal/tasks"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

type assessmentRunnerAdapter struct {
	svc *evaluation.Service
}

func (a assessmentRunnerAdapter) AssessJob(ctx context.Context, jobID, candidateID uuid.UUID, force bool) error {
	_, err := a.svc.AssessJob(ctx, jobID, candidateID, force)
	return err
}

// StoreOpener opens a domain.Store from DATABASE_URL and returns an optional cleanup function.
var StoreOpener = openPGStore

func openPGStore(ctx context.Context, databaseURL string) (domain.Store, func(), error) {
	pgStore, err := store.NewPGStore(ctx, databaseURL)
	if err != nil {
		return nil, nil, err
	}
	if err := pgStore.MigrateUp(ctx); err != nil {
		pgStore.Close()
		return nil, nil, fmt.Errorf("run database migrations: %w", err)
	}
	return pgStore, pgStore.Close, nil
}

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

	llmClient, err := platform.NewLLMClient(cfg)
	if err != nil {
		logger.Error("failed to initialize llm client", "error", err)
		os.Exit(1)
	}

	if err := RunWorker(ctx, cfg, logger, store, enqueuer, browserClient, llmClient); err != nil {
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
	llmClient domain.LLMClient,
) error {
	appSvc := application.NewService(store, enqueuer)
	registry := adapters.NewDefaultRegistry(adapters.NewHTTPClient(cfg.RequestTimeout))
	discoverySvc := discovery.NewService(store, registry, enqueuer, logger)
	evalSvc := evaluation.NewService(store, llmClient)
	prepSvc := preparation.NewService(store, llmClient)
	objStore, err := storage.NewObjectStorage(cfg)
	if err != nil {
		return fmt.Errorf("init object storage: %w", err)
	}
	mux := tasks.NewWorkerMux(tasks.WorkerDeps{
		Logger:          logger,
		Store:           store,
		Enqueuer:        enqueuer,
		AppService:      appSvc,
		BrowserExecutor: browserExecutor,
		Discovery:       discoverySvc,
		Assessment:      assessmentRunnerAdapter{svc: evalSvc},
		Preparation:     prepSvc,
		ObjectStorage:   objStore,
		LLMClient:       llmClient,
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
