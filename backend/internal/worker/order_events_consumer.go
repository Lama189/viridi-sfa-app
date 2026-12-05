package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/firebase"
	"github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/payments"
	"github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/telegram"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
)

type OrderEventsConsumer struct {
	conn        *amqp.Connection
	uowManager  uow.Manager
	push        *firebase.PushService
	tg          *telegram.Notifier
	clickFiscal *payments.ClickFiscalClient
	logger      *slog.Logger
}

func NewOrderEventsConsumer(
	conn *amqp.Connection,
	uowManager uow.Manager,
	push *firebase.PushService,
	tg *telegram.Notifier,
	logger *slog.Logger,
) *OrderEventsConsumer {
	return &OrderEventsConsumer{
		conn:       conn,
		uowManager: uowManager,
		push:       push,
		tg:         tg,
		logger:     logger,
	}
}

func (c *OrderEventsConsumer) WithClickFiscal(cf *payments.ClickFiscalClient) *OrderEventsConsumer {
	c.clickFiscal = cf
	return c
}

func (c *OrderEventsConsumer) Run(ctx context.Context) error {
	ch, err := c.conn.Channel()
	if err != nil {
		return fmt.Errorf("open channel: %w", err)
	}
	defer ch.Close()

	if err := ch.ExchangeDeclare("orders", "topic", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare orders exchange: %w", err)
	}

	q, err := ch.QueueDeclare("viridi_order_events", true, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("declare queue: %w", err)
	}
	if err := ch.QueueBind(q.Name, "order.*", "orders", false, nil); err != nil {
		return fmt.Errorf("bind queue: %w", err)
	}
	if _, err := ch.QueueDeclare("viridi_order_events_dlq", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare dlq: %w", err)
	}
	if _, err := ch.QueueDeclare("viridi_order_events_retry", true, false, false, false, amqp.Table{
		"x-dead-letter-exchange": "orders",
	}); err != nil {
		return fmt.Errorf("declare retry queue: %w", err)
	}
	if err := ch.QueueBind(q.Name, "viridi_order_events_retry", "orders", false, nil); err != nil {
		return fmt.Errorf("bind retry routing key: %w", err)
	}

	msgs, err := ch.Consume(q.Name, "viridi-order-events-worker", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume queue: %w", err)
	}

	c.logger.Info("order events consumer started")
	for {
		select {
		case <-ctx.Done():
			c.logger.Info("order events consumer stopping")
			return nil
		case d, ok := <-msgs:
			if !ok {
				return fmt.Errorf("rabbitmq delivery channel closed")
			}
			if err := c.handleDelivery(ctx, d); err != nil {
				c.logger.Error("failed to handle order event", slog.String("routing_key", c.effectiveRoutingKey(d)), slog.Any("error", err))
				if rErr := c.requeueOrDLQ(ctx, ch, d); rErr != nil {
					c.logger.Error("failed to requeue or dlq order event", slog.Any("error", rErr))
					_ = d.Nack(false, true)
				} else {
					_ = d.Ack(false)
				}
			} else {
				_ = d.Ack(false)
			}
		}
	}
}

func (c *OrderEventsConsumer) effectiveRoutingKey(d amqp.Delivery) string {
	if d.Headers != nil {
		if orig, ok := d.Headers["x-orig-routing-key"].(string); ok && orig != "" {
			return orig
		}
	}
	return d.RoutingKey
}

func (c *OrderEventsConsumer) requeueOrDLQ(ctx context.Context, ch *amqp.Channel, d amqp.Delivery) error {
	const maxRetries = 5
	retries := 0
	if d.Headers != nil {
		switch v := d.Headers["x-retry-count"].(type) {
		case int32:
			retries = int(v)
		case int64:
			retries = int(v)
		case int:
			retries = v
		}
	}

	origKey := c.effectiveRoutingKey(d)
	headers := amqp.Table{
		"x-retry-count":      int32(retries + 1),
		"x-orig-routing-key": origKey,
	}

	if retries >= maxRetries {
		return ch.PublishWithContext(ctx, "", "viridi_order_events_dlq", false, false, amqp.Publishing{
			ContentType:  d.ContentType,
			DeliveryMode: amqp.Persistent,
			Headers:      headers,
			Body:         d.Body,
		})
	}

	delayMs := (5 * time.Second * (1 << retries)).Milliseconds()
	return ch.PublishWithContext(ctx, "", "viridi_order_events_retry", false, false, amqp.Publishing{
		ContentType:  d.ContentType,
		DeliveryMode: amqp.Persistent,
		Expiration:   strconv.FormatInt(delayMs, 10),
		Headers:      headers,
		Body:         d.Body,
	})
}

func (c *OrderEventsConsumer) handleDelivery(ctx context.Context, d amqp.Delivery) error {
	routingKey := c.effectiveRoutingKey(d)
	var payload map[string]any
	if err := json.Unmarshal(d.Body, &payload); err != nil {
		return err
	}

	orderIDStr, _ := payload["order_id"].(string)
	rpIDStr, _ := payload["retail_point_id"].(string)
	rpID, err := uuid.Parse(rpIDStr)
	if err != nil {
		return nil
	}

	var assignedEmployeeID *uuid.UUID
	var clientChatID *int64
	err = c.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		assignment, err := u.RetailPointAssignments().GetByRetailPointID(ctx, rpID)
		if err != nil {
			return err
		}
		if assignment != nil && assignment.EmployeeID != nil {
			assignedEmployeeID = assignment.EmployeeID
			n := domain.NewNotification(
				*assignment.EmployeeID,
				"Order Update",
				fmt.Sprintf("Order %s event: %s", orderIDStr, routingKey),
				routingKey,
				payload,
			)
			if err := u.Notifications().Add(ctx, n); err != nil {
				return err
			}
		}
		orderID, err := uuid.Parse(orderIDStr)
		if err == nil {
			order, err := u.Orders().GetByID(ctx, orderID)
			if err == nil && order != nil {
				cl, err := u.Clients().GetByID(ctx, order.CreatedByID)
				if err == nil && cl != nil && cl.TelegramChatID != nil {
					clientChatID = cl.TelegramChatID
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	if assignedEmployeeID != nil && c.push != nil {
		_, _ = c.push.SendToEmployee(ctx, *assignedEmployeeID, "Order Update", fmt.Sprintf("Event: %s", routingKey), map[string]string{
			"order_id":   orderIDStr,
			"event_type": routingKey,
		})
	}
	if clientChatID != nil && c.tg != nil {
		c.tg.SendNotification(ctx, *clientChatID, fmt.Sprintf("Order %s: %s", orderIDStr, routingKey))
	}
	if routingKey == string(domain.OrderEventPaid) && c.clickFiscal != nil {
		if provider, _ := payload["provider"].(string); provider == string(domain.PaymentProviderClick) {
			if txIDStr, _ := payload["payment_tx_id"].(string); txIDStr != "" {
				if txID, err := uuid.Parse(txIDStr); err == nil {
					if err := c.clickFiscal.SendReceipt(ctx, txID); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}
