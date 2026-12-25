package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/payments"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
)

const orderAssignedNotification = "order_assigned_to_visit"

type PushSender interface {
	SendToEmployee(ctx context.Context, employeeID uuid.UUID, title, body string, data map[string]string) (int, error)
}

type OrderEventsConsumer struct {
	conn        *amqp.Connection
	uowManager  uow.Manager
	push        PushSender
	clickFiscal *payments.ClickFiscalClient
	logger      *slog.Logger
}

func NewOrderEventsConsumer(
	conn *amqp.Connection,
	uowManager uow.Manager,
	push PushSender,
	logger *slog.Logger,
) *OrderEventsConsumer {
	return &OrderEventsConsumer{
		conn:       conn,
		uowManager: uowManager,
		push:       push,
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
			MessageId:    d.MessageId,
			ContentType:  d.ContentType,
			DeliveryMode: amqp.Persistent,
			Headers:      headers,
			Body:         d.Body,
		})
	}

	delayMs := (5 * time.Second * (1 << retries)).Milliseconds()
	return ch.PublishWithContext(ctx, "", "viridi_order_events_retry", false, false, amqp.Publishing{
		MessageId:    d.MessageId,
		ContentType:  d.ContentType,
		DeliveryMode: amqp.Persistent,
		Expiration:   strconv.FormatInt(delayMs, 10),
		Headers:      headers,
		Body:         d.Body,
	})
}

func (c *OrderEventsConsumer) handleDelivery(ctx context.Context, d amqp.Delivery) error {
	var payload map[string]any
	if err := json.Unmarshal(d.Body, &payload); err != nil {
		return err
	}
	switch domain.OrderEventType(c.effectiveRoutingKey(d)) {
	case domain.OrderEventPlanned:
		return c.notifyOrderPlanned(ctx, d.MessageId, payload)
	case domain.OrderEventPaid:
		return c.sendClickReceipt(ctx, payload)
	default:
		return nil
	}
}

func (c *OrderEventsConsumer) notifyOrderPlanned(ctx context.Context, messageID string, payload map[string]any) error {
	orderID, err := uuid.Parse(payloadString(payload, "order_id"))
	if err != nil {
		return fmt.Errorf("parse order_id: %w", err)
	}
	planDate, err := time.Parse(time.DateOnly, payloadString(payload, "plan_date"))
	if err != nil {
		return fmt.Errorf("parse plan_date: %w", err)
	}

	var notification *domain.Notification
	var pushBody string
	var pushData map[string]string
	created := false
	err = c.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		order, err := u.Orders().GetByID(ctx, orderID)
		if err != nil || order == nil {
			return err
		}
		assignment, err := u.RetailPointAssignments().GetByRetailPointID(ctx, order.RetailPointID)
		if err != nil {
			return err
		}
		if assignment == nil || assignment.EmployeeID == nil {
			return nil
		}
		pointName := "Торговая точка"
		point, err := u.RetailPoints().GetByID(ctx, order.RetailPointID)
		if err != nil {
			return err
		}
		if point != nil {
			pointName = point.Name
		}

		date := planDate.Format("02.01.2006")
		pushBody = fmt.Sprintf("Точка «%s», %s", pointName, date)
		pushData = map[string]string{
			"order_id":          order.ID.String(),
			"retail_point_id":   order.RetailPointID.String(),
			"retail_point_name": pointName,
			"planned_visit_id":  payloadString(payload, "planned_visit_id"),
			"plan_date":         planDate.Format(time.DateOnly),
			"total_amount":      order.TotalAmount.String(),
			"total_volume":      order.TotalVolume.String(),
			"notification_type": orderAssignedNotification,
		}
		data := make(map[string]any, len(pushData))
		for key, value := range pushData {
			data[key] = value
		}
		data["total_amount"] = order.TotalAmount.InexactFloat64()
		data["total_volume"] = order.TotalVolume.InexactFloat64()

		notification = domain.NewNotification(
			*assignment.EmployeeID,
			"Заказ назначен на ваш визит",
			fmt.Sprintf("Заказ #%s назначен на визит в торговую точку «%s» %s.", order.ID.String()[:8], pointName, date),
			orderAssignedNotification,
			data,
		)
		if id, err := uuid.Parse(messageID); err == nil {
			notification.ID = id
		}
		created, err = u.Notifications().AddOnce(ctx, notification)
		return err
	})
	if err != nil {
		return err
	}
	if !created || c.push == nil {
		return nil
	}
	if _, err := c.push.SendToEmployee(ctx, notification.EmployeeID, notification.Title, pushBody, pushData); err != nil {
		c.logger.Warn("failed to send push notification", slog.String("order_id", orderID.String()), slog.Any("error", err))
	}
	return nil
}

func (c *OrderEventsConsumer) sendClickReceipt(ctx context.Context, payload map[string]any) error {
	if c.clickFiscal == nil || payloadString(payload, "provider") != string(domain.PaymentProviderClick) {
		return nil
	}
	txID, err := uuid.Parse(payloadString(payload, "payment_tx_id"))
	if err != nil {
		return nil
	}
	return c.clickFiscal.SendReceipt(ctx, txID)
}

func payloadString(payload map[string]any, key string) string {
	value, _ := payload[key].(string)
	return value
}
