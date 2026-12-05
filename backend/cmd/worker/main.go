package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/Lama189/viridi-sfa-app/backend/internal/config"
	"github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/clustering"
	"github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/firebase"
	"github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/payments"
	"github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/rabbitmq"
	"github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/security"
	"github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/telegram"
	"github.com/Lama189/viridi-sfa-app/backend/internal/logger"
	"github.com/Lama189/viridi-sfa-app/backend/internal/repository/postgres"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/retail"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/visits"
	"github.com/Lama189/viridi-sfa-app/backend/internal/worker"
	amqp "github.com/rabbitmq/amqp091-go"
)

func main() {
	mode := flag.String("mode", os.Getenv("WORKER_MODE"), "worker mode: outbox | order-events | route-scheduler")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg := config.MustLoad()
	log := logger.New(cfg.Log.Level, cfg.Log.Format, "viridi-worker-"+*mode)
	slog.SetDefault(log)

	pgPool, err := postgres.NewPool(ctx, postgres.Config{DSN: cfg.Postgres.URL})
	if err != nil {
		log.Error("failed to init postgres", slog.Any("error", err))
		os.Exit(1)
	}
	defer pgPool.Close()

	uowManager := postgres.NewUnitOfWorkManager(pgPool)

	switch *mode {
	case "outbox":
		conn, err := amqp.Dial(cfg.RabbitMQ.URL)
		if err != nil {
			log.Error("failed to connect rabbitmq", slog.Any("error", err))
			os.Exit(1)
		}
		defer conn.Close()

		pub, err := rabbitmq.NewPublisher(conn, log.With("component", "publisher"))
		if err != nil {
			log.Error("failed to create publisher", slog.Any("error", err))
			os.Exit(1)
		}
		defer pub.Close()

		relay := worker.NewOutboxRelay(uowManager, pub, cfg.Relay, log)
		if err := relay.Run(ctx); err != nil {
			log.Error("outbox relay exited with error", slog.Any("error", err))
			os.Exit(1)
		}

	case "order-events":
		conn, err := amqp.Dial(cfg.RabbitMQ.URL)
		if err != nil {
			log.Error("failed to connect rabbitmq", slog.Any("error", err))
			os.Exit(1)
		}
		defer conn.Close()

		pushSvc, err := firebase.NewPushService(ctx, cfg.Firebase.CredentialsPath, uowManager, log.With("component", "firebase"))
		if err != nil {
			log.Warn("firebase init failed, continuing without push", slog.Any("error", err))
		}
		tgNotifier := telegram.NewNotifier(cfg.Telegram.BotToken, log.With("component", "telegram"))
		clickFiscal := payments.NewClickFiscalClient(cfg.Click, cfg.Fiscal, uowManager, log.With("component", "click_fiscal"))

		consumer := worker.NewOrderEventsConsumer(conn, uowManager, pushSvc, tgNotifier, log).WithClickFiscal(clickFiscal)
		if err := consumer.Run(ctx); err != nil {
			log.Error("order events consumer exited with error", slog.Any("error", err))
			os.Exit(1)
		}

	case "route-scheduler":
		clusteringClient, err := clustering.NewClient(cfg.Clustering.GRPCAddr, cfg.Clustering.Timeout)
		if err != nil {
			log.Error("failed to connect clustering grpc", slog.Any("error", err))
			os.Exit(1)
		}
		defer clusteringClient.Close()

		sec := security.NewUtils(cfg.Auth)
		retailSvc := retail.NewService(uowManager, sec, log.With("component", "retail"))
		visitsSvc := visits.NewService(uowManager, clusteringClient, retailSvc, cfg.Business.MinDeliveryDaysOffset, log.With("component", "visits"))

		sched := worker.NewRouteScheduler(visitsSvc, cfg.Scheduler, log)
		if err := sched.Run(ctx); err != nil {
			log.Error("route scheduler exited with error", slog.Any("error", err))
			os.Exit(1)
		}

	default:
		log.Error("unknown worker mode, expected: outbox | order-events | route-scheduler", slog.String("mode", *mode))
		os.Exit(1)
	}
}
