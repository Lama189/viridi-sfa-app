package orders

import (
	"context"
	"testing"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
)

func TestConfirmAssignsOrderToNextVisitPlan(t *testing.T) {
	today := time.Now().UTC().Truncate(24 * time.Hour)
	cases := []struct {
		name     string
		assigned bool
		planDate time.Time
		planned  bool
	}{
		{"tomorrow plan", true, today.AddDate(0, 0, 1), true},
		{"today is too early", true, today, false},
		{"point without agent", false, today.AddDate(0, 0, 1), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, u, wh, rp, prod := setupOrdersTest()
			ctx := context.Background()
			empID := u.addEmployee()
			if tc.assigned {
				u.assigns.assignment = domain.NewRetailPointAssignment(rp.ID, &empID)
			}
			u.plans.plan = domain.NewVisitPlan(empID, tc.planDate)

			ord, err := svc.CreateOrder(ctx, CreateOrderDTO{
				WarehouseID: wh.ID, CreatedByID: empID, RetailPointID: rp.ID,
				Items: []OrderItemInput{{ProductID: prod.ID, Quantity: 1}},
			}, domain.ActorEmployee)
			if err != nil {
				t.Fatal(err)
			}
			got, err := svc.TransitionOrderStatus(ctx, ord.ID, empID, "confirm", nil)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != domain.OrderStatusConfirmed {
				t.Fatalf("unexpected status %s", got.Status)
			}

			var event *domain.OutboxMessage
			for _, m := range u.outbox.msgs {
				if m.EventType == string(domain.OrderEventPlanned) {
					event = m
				}
			}
			if !tc.planned {
				if got.PlannedVisitID != nil || event != nil {
					t.Fatalf("order must stay unplanned, got plan=%v event=%v", got.PlannedVisitID, event)
				}
				return
			}
			if got.PlannedVisitID == nil || *got.PlannedVisitID != u.plans.plan.ID || got.PlannedDeliveryDate == nil {
				t.Fatalf("order is not planned: %+v", got)
			}
			if event == nil || event.Payload["plan_date"] != tc.planDate.Format("2006-01-02") ||
				event.Payload["created_by_id"] != empID.String() {
				t.Fatalf("unexpected order.planned event: %+v", event)
			}
		})
	}
}

func TestDeliverResolvesVisitAndPlan(t *testing.T) {
	today := time.Now().UTC().Truncate(24 * time.Hour)
	cases := []struct {
		name       string
		visitHere  bool
		explicit   bool
		planDate   time.Time
		wantVisit  bool
		wantPlaned bool
	}{
		{"active visit, planned for today", true, false, today, true, true},
		{"active visit, planned for another day", true, false, today.AddDate(0, 0, 1), true, false},
		{"active visit at another point", false, false, today, false, false},
		{"explicit visit id", true, true, today, true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, u, wh, rp, prod := setupOrdersTest()
			ctx := context.Background()
			empID := u.addEmployee()
			point := rp.ID
			if !tc.visitHere {
				point = uuid.New()
			}
			visit := domain.NewVisit(empID, point)
			if err := visit.Start(); err != nil {
				t.Fatal(err)
			}
			u.visits.visit = visit
			u.plans.plan = domain.NewVisitPlan(empID, tc.planDate)

			ord, err := svc.CreateOrder(ctx, CreateOrderDTO{
				WarehouseID: wh.ID, CreatedByID: empID, RetailPointID: rp.ID,
				Items: []OrderItemInput{{ProductID: prod.ID, Quantity: 1}},
			}, domain.ActorEmployee)
			if err != nil {
				t.Fatal(err)
			}
			u.orders.items[ord.ID].PlannedVisitID = &u.plans.plan.ID

			var visitID *uuid.UUID
			if tc.explicit {
				visitID = &visit.ID
			}
			got, err := svc.TransitionOrderStatus(ctx, ord.ID, empID, "deliver", visitID)
			if err != nil {
				t.Fatal(err)
			}
			if hasVisit := got.ActualVisitID != nil && *got.ActualVisitID == visit.ID; hasVisit != tc.wantVisit {
				t.Fatalf("actual visit: got %v, want set=%v", got.ActualVisitID, tc.wantVisit)
			}
			if (got.PlannedVisitID != nil) != tc.wantPlaned {
				t.Fatalf("planned visit: got %v, want set=%v", got.PlannedVisitID, tc.wantPlaned)
			}
		})
	}
}
