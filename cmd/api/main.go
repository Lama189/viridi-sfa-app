package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/Lama189/viridi-sfa-app/internal/config"
	"github.com/Lama189/viridi-sfa-app/internal/logger"
	"github.com/Lama189/viridi-sfa-app/internal/repository/postgres"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg := config.MustLoad()
	log := logger.New(cfg.Log.Level, cfg.Log.Format, "viridi-api")
	slog.SetDefault(log)

	pgPool, err := postgres.NewPool(ctx, postgres.Config{
		DSN: cfg.Postgres.URL,
	})
	if err != nil {
		log.Error("failed to init postgres", slog.Any("error", err))
		os.Exit(1)
	}
	defer pgPool.Close()

	if err := postgres.RunMigrations(ctx, pgPool); err != nil {
		log.Error("failed to apply migrations", slog.Any("error", err))
		os.Exit(1)
	}

	log.Info("viridi-api skeleton initialized")
	<-ctx.Done()
}
