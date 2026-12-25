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

	"github.com/Lama189/viridi-sfa-app/backend/internal/config"
	deliveryhttp "github.com/Lama189/viridi-sfa-app/backend/internal/delivery/http"
	"github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/clustering"
	infraPayments "github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/payments"
	"github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/redis"
	"github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/security"
	"github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/storage"
	"github.com/Lama189/viridi-sfa-app/backend/internal/logger"
	"github.com/Lama189/viridi-sfa-app/backend/internal/repository/postgres"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/analytics"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/auth"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/catalog"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/orders"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/payments"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/retail"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/visits"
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

	var rateLimiter *redis.RateLimiter
	var authCache *redis.AuthCache
	if cfg.Redis.URL != "" {
		redisClient, err := redis.NewClient(ctx, cfg.Redis.URL)
		if err != nil {
			log.Warn("failed to init redis, rate limiting and auth cache disabled", slog.Any("error", err))
		} else {
			defer redisClient.Close()
			rateLimiter = redis.NewRateLimiter(redisClient, log.With("component", "rate_limiter"))
			authCache = redis.NewAuthCache(redisClient, log.With("component", "auth_cache"))
		}
	}

	var minioStore *storage.MinioStorage
	if cfg.Storage.Endpoint != "" && cfg.Storage.AccessKeyID != "" {
		minioStore, err = storage.NewMinioStorage(ctx, cfg.Storage)
		if err != nil {
			log.Warn("failed to init minio storage", slog.Any("error", err))
		}
	}

	clusteringClient, err := clustering.NewClient(cfg.Clustering.GRPCAddr, cfg.Clustering.Timeout)
	if err != nil {
		log.Warn("failed to init clustering grpc client", slog.Any("error", err))
	} else {
		defer clusteringClient.Close()
	}

	uowManager := postgres.NewUnitOfWorkManager(pgPool)
	sec := security.NewUtils(cfg.Auth)

	authSvc := auth.NewService(uowManager, sec, cfg.Telegram.BotToken, log.With("component", "auth_service")).
		WithCache(authCache, cfg.Auth.RefreshTokenExpireDays)
	catalogSvc := catalog.NewService(uowManager, minioStore, log.With("component", "catalog_service"))
	retailSvc := retail.NewService(uowManager, sec, log.With("component", "retail_service"))
	ordersSvc := orders.NewService(uowManager, catalogSvc, cfg.Business.MinDeliveryDaysOffset, log.With("component", "orders_service"))
	clickFiscal := infraPayments.NewClickFiscalClient(cfg.Click, cfg.Fiscal, uowManager, log.With("component", "click_fiscal"))
	paymentsSvc := payments.NewService(uowManager, cfg.Payme, cfg.Click, cfg.Fiscal, clickFiscal, log.With("component", "payments_service"))
	visitsSvc := visits.NewService(uowManager, clusteringClient, retailSvc, cfg.Business.MinDeliveryDaysOffset, log.With("component", "visits_service"))
	analyticsSvc := analytics.NewService(uowManager, log.With("component", "analytics_service"))

	router := deliveryhttp.NewRouter(deliveryhttp.RouterDeps{
		Config:       cfg,
		Logger:       log.With("component", "http"),
		Security:     sec,
		RateLimiter:  rateLimiter,
		AuthSvc:      authSvc,
		CatalogSvc:   catalogSvc,
		RetailSvc:    retailSvc,
		OrdersSvc:    ordersSvc,
		PaymentsSvc:  paymentsSvc,
		VisitsSvc:    visitsSvc,
		AnalyticsSvc: analyticsSvc,
	})

	srv := &http.Server{
		Addr:         cfg.HTTP.Port,
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		log.Info("http server listening", slog.String("addr", cfg.HTTP.Port))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("http server failed", slog.Any("error", err))
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	log.Info("shutting down http server")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("http server forced shutdown", slog.Any("error", err))
	}
}
