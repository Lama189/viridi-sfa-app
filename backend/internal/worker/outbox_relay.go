package worker

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/config"
	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	amqp "github.com/rabbitmq/amqp091-go"
)

type EventPublisher interface {
	Publish(ctx context.Context, msg *domain.OutboxMessage) error
	Closed() <-chan *amqp.Error
}

type OutboxRelay struct {
	uowManager uow.Manager
	publisher  EventPublisher
	cfg        config.RelayConfig
	logger     *slog.Logger
}

func NewOutboxRelay(uowManager uow.Manager, publisher EventPublisher, cfg config.RelayConfig, logger *slog.Logger) *OutboxRelay {
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = time.Second
	}
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = 50
	}
	return &OutboxRelay{
		uowManager: uowManager,
		publisher:  publisher,
		cfg:        cfg,
		logger:     logger,
	}
}

func (r *OutboxRelay) Run(ctx context.Context) error {
	r.logger.Info("outbox relay started", slog.Duration("poll_interval", r.cfg.PollInterval))
	ticker := time.NewTicker(r.cfg.PollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			r.logger.Info("outbox relay stopping")
			return nil
		case reason := <-r.publisher.Closed():
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("rabbitmq publisher channel closed: %v", reason)
		case <-ticker.C:
			if err := r.processBatch(ctx); err != nil {
				r.logger.Error("outbox relay batch failed", slog.Any("error", err))
			}
		}
	}
}

func (r *OutboxRelay) processBatch(ctx context.Context) error {
	var publishErr error
	err := r.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		msgs, err := u.Outbox().ListUnprocessed(ctx, r.cfg.BatchSize)
		if err != nil {
			return err
		}
		for _, msg := range msgs {
			if err := r.publisher.Publish(ctx, msg); err != nil {
				r.logger.Error("failed to publish outbox message", slog.String("id", msg.ID.String()), slog.Any("error", err))
				publishErr = err
				return nil
			}
			if err := u.Outbox().MarkProcessed(ctx, msg.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return publishErr
}
