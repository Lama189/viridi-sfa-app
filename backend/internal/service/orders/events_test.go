package orders

import (
	"context"
	"testing"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
)

// The Telegram bot picks the handler by event_type and needs created_by_id to find the client.
func TestOrderEventsCarryFieldsRequiredByBot(t *testing.T) {
	svc, u, wh, rp, prod := setupOrdersTest()
	ctx := context.Background()
	empID := u.addEmployee()
	u.assigns.assignment = domain.NewRetailPointAssignment(rp.ID, &empID)
	u.plans.plan = domain.NewVisitPlan(empID, time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 1))

	for _, actions := range [][]string{
		{"confirm", "start_assembly", "complete_assembly", "load", "ship", "deliver"},
		{"cancel"},
	} {
		ord, err := svc.CreateOrder(ctx, CreateOrderDTO{
			WarehouseID: wh.ID, CreatedByID: empID, RetailPointID: rp.ID,
			Items: []OrderItemInput{{ProductID: prod.ID, Quantity: 1}},
		}, domain.ActorEmployee)
		if err != nil {
			t.Fatal(err)
		}
		for _, action := range actions {
			if _, err := svc.TransitionOrderStatus(ctx, ord.ID, empID, action, nil); err != nil {
				t.Fatalf("%s: %v", action, err)
			}
		}
	}

	if len(u.outbox.msgs) != 10 {
		t.Fatalf("expected 10 events, got %d", len(u.outbox.msgs))
	}
	for _, m := range u.outbox.msgs {
		if m.Payload["event_type"] != m.EventType {
			t.Fatalf("%s: event_type is %v", m.EventType, m.Payload["event_type"])
		}
		for _, key := range []string{"order_id", "warehouse_id", "retail_point_id", "created_by_id"} {
			if v, _ := m.Payload[key].(string); v == "" {
				t.Fatalf("%s: %s is empty", m.EventType, key)
			}
		}
		_, hasEmployee := m.Payload["employee_id"]
		wantEmployee := m.EventType != string(domain.OrderEventCreated) &&
			m.EventType != string(domain.OrderEventPlanned) &&
			m.EventType != string(domain.OrderEventCancelled)
		if hasEmployee != wantEmployee {
			t.Fatalf("%s: employee_id present=%v", m.EventType, hasEmployee)
		}
	}
}
