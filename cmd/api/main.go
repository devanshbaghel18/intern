package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/devansh/internpilot/internal/application"
	"github.com/devansh/internpilot/internal/auth"
	"github.com/devansh/internpilot/internal/config"
	"github.com/devansh/internpilot/internal/domain"
	"github.com/devansh/internpilot/internal/httpapi"
	"github.com/devansh/internpilot/internal/platform"
	"github.com/devansh/internpilot/internal/storage"
	"github.com/devansh/internpilot/internal/store"
	"github.com/devansh/internpilot/internal/tasks"
)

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
	logger.Info("starting internpilot api", "config", cfg)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if StoreOpener == nil {
		logger.Error("store implementation is not wired; cannot start API server without domain.Store")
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

	redisClient := platform.NewRedisClient(cfg)
	defer redisClient.Close()

	enqueuer := tasks.NewAsynqEnqueuer(cfg)
	defer enqueuer.Close()

	browserClient := platform.NewBrowserHTTPClient(cfg)

	if err := RunServer(ctx, cfg, logger, store, enqueuer, browserClient, func(c context.Context) error {
		return platform.PingRedis(c, redisClient)
	}); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("api server exited with error", "error", err)
		os.Exit(1)
	}
	logger.Info("internpilot api stopped cleanly")
}

// RunServer wires services and runs the HTTP server until ctx is cancelled.
func RunServer(
	ctx context.Context,
	cfg config.Config,
	logger *slog.Logger,
	store domain.Store,
	enqueuer domain.TaskEnqueuer,
	browserExecutor domain.BrowserExecutor,
	redisPing func(context.Context) error,
) error {
	authSvc := auth.NewService(store, cfg.AuthSessionTTL, cfg.AuthCookieSecure)
	if cfg.AuthBootstrapEmail != "" && cfg.AuthBootstrapPassword != "" {
		if _, err := authSvc.EnsureBootstrapUser(ctx, cfg.AuthBootstrapEmail, cfg.AuthBootstrapPassword); err != nil {
			return fmt.Errorf("ensure bootstrap user: %w", err)
		}
	}

	appSvc := application.NewService(store, enqueuer)
	objStore, err := storage.NewObjectStorage(cfg)
	if err != nil {
		return fmt.Errorf("init object storage: %w", err)
	}
	router := httpapi.NewRouter(httpapi.RouterDeps{
		Config:          cfg,
		Logger:          logger,
		Store:           store,
		AuthService:     authSvc,
		AppService:      appSvc,
		Enqueuer:        enqueuer,
		BrowserExecutor: browserExecutor,
		ObjectStorage:   objStore,
		RedisPing:       redisPing,
	})

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router,
		ReadHeaderTimeout: cfg.RequestTimeout,
		IdleTimeout:       cfg.RequestTimeout * 2,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("http server listening", "addr", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		logger.Info("shutting down http server")
		return srv.Shutdown(shutdownCtx)
	case err := <-errCh:
		return err
	}
}
