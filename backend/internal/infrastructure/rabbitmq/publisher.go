package rabbitmq

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	amqp "github.com/rabbitmq/amqp091-go"
)

type Publisher struct {
	channel *amqp.Channel
	closed  <-chan *amqp.Error
	logger  *slog.Logger
}

func NewPublisher(conn *amqp.Connection, logger *slog.Logger) (*Publisher, error) {
	ch, err := conn.Channel()
	if err != nil {
		return nil, fmt.Errorf("open rabbitmq channel: %w", err)
	}
	if err := ch.ExchangeDeclare(
		"orders",
		"topic",
		true,
		false,
		false,
		false,
		nil,
	); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("declare orders exchange: %w", err)
	}
	return &Publisher{
		channel: ch,
		closed:  ch.NotifyClose(make(chan *amqp.Error, 1)),
		logger:  logger,
	}, nil
}

func (p *Publisher) Closed() <-chan *amqp.Error {
	return p.closed
}

func (p *Publisher) Close() error {
	if p.channel != nil {
		return p.channel.Close()
	}
	return nil
}

func (p *Publisher) Publish(ctx context.Context, msg *domain.OutboxMessage) error {
	body, err := json.Marshal(msg.Payload)
	if err != nil {
		return fmt.Errorf("marshal outbox payload: %w", err)
	}

	p.logger.Info("publishing event",
		slog.String("event_type", msg.EventType),
		slog.String("aggregate_id", msg.AggregateID.String()),
	)

	err = p.channel.PublishWithContext(
		ctx,
		"orders",
		msg.EventType,
		false,
		false,
		amqp.Publishing{
			MessageId:    msg.ID.String(),
			ContentType:  "application/json",
			DeliveryMode: amqp.Persistent,
			Body:         body,
			Headers: amqp.Table{
				"event_type":     msg.EventType,
				"aggregate_type": string(msg.AggregateType),
				"aggregate_id":   msg.AggregateID.String(),
			},
		},
	)
	if err != nil {
		return fmt.Errorf("publish rabbitmq message: %w", err)
	}
	return nil
}
