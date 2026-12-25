package orders

import (
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
)

func newOrderEvent(eventType domain.OrderEventType, o *domain.Order, extra map[string]any) *domain.OutboxMessage {
	payload := map[string]any{
		"event_type":       string(eventType),
		"order_id":         o.ID.String(),
		"warehouse_id":     o.WarehouseID.String(),
		"retail_point_id":  o.RetailPointID.String(),
		"created_by_id":    o.CreatedByID.String(),
		"planned_visit_id": optionalID(o.PlannedVisitID),
		"actual_visit_id":  optionalID(o.ActualVisitID),
		"status":           string(o.Status),
		"total_amount":     o.TotalAmount.String(),
	}
	for k, v := range extra {
		payload[k] = v
	}
	return domain.NewOutboxMessage(string(eventType), domain.AggregateOrder, o.ID, payload, time.Now().UTC())
}

func optionalID(id *uuid.UUID) any {
	if id == nil {
		return nil
	}
	return id.String()
}
