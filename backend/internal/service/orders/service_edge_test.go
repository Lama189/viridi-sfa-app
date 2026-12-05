package orders

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
)

func TestOrdersValidationAndStateMachineEdgeCases(t *testing.T) {
	svc, u, wh, rp, prod := setupOrdersTest()
	ctx := context.Background()
	empID := uuid.New()

	cases := []struct {
		name    string
		setup   func()
		dto     CreateOrderDTO
		wantErr error
	}{
		{
			name: "inactive warehouse",
			setup: func() {
				wh.IsActive = false
			},
			dto:     CreateOrderDTO{WarehouseID: wh.ID, CreatedByID: empID, RetailPointID: rp.ID, Items: []OrderItemInput{{ProductID: prod.ID, Quantity: 1}}},
			wantErr: domain.ErrWarehouseInactive,
		},
		{
			name: "inactive retail point",
			setup: func() {
				wh.IsActive = true
				rp.IsActive = false
			},
			dto:     CreateOrderDTO{WarehouseID: wh.ID, CreatedByID: empID, RetailPointID: rp.ID, Items: []OrderItemInput{{ProductID: prod.ID, Quantity: 1}}},
			wantErr: domain.ErrRetailPointInactive,
		},
		{
			name: "unknown warehouse",
			setup: func() {
				rp.IsActive = true
			},
			dto:     CreateOrderDTO{WarehouseID: uuid.New(), CreatedByID: empID, RetailPointID: rp.ID, Items: []OrderItemInput{{ProductID: prod.ID, Quantity: 1}}},
			wantErr: domain.ErrWarehouseNotFound,
		},
		{
			name:    "unknown product",
			setup:   func() {},
			dto:     CreateOrderDTO{WarehouseID: wh.ID, CreatedByID: empID, RetailPointID: rp.ID, Items: []OrderItemInput{{ProductID: uuid.New(), Quantity: 1}}},
			wantErr: domain.ErrProductNotFound,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.setup()
			if _, err := svc.CreateOrder(ctx, tc.dto, domain.ActorEmployee); !errors.Is(err, tc.wantErr) {
				t.Fatalf("expected %v, got %v", tc.wantErr, err)
			}
		})
	}

	// Full happy path: pending -> confirmed -> assembly_started -> assembled -> loaded -> shipped -> delivered
	wh.IsActive = true
	rp.IsActive = true
	ord, err := svc.CreateOrder(ctx, CreateOrderDTO{
		WarehouseID:   wh.ID,
		CreatedByID:   empID,
		RetailPointID: rp.ID,
		Items:         []OrderItemInput{{ProductID: prod.ID, Quantity: 2}},
	}, domain.ActorEmployee)
	if err != nil {
		t.Fatalf("create order failed: %v", err)
	}

	// Invalid transition pending -> ship
	if _, err := svc.TransitionOrderStatus(ctx, ord.ID, empID, "ship", nil); !errors.Is(err, domain.ErrInvalidOrderStatus) {
		t.Fatalf("expected ErrInvalidOrderStatus on pending->ship, got %v", err)
	}

	for _, action := range []string{"confirm", "start_assembly", "complete_assembly", "load", "ship", "deliver"} {
		if _, err := svc.TransitionOrderStatus(ctx, ord.ID, empID, action, nil); err != nil {
			t.Fatalf("action %s failed: %v", action, err)
		}
	}

	// Cannot cancel delivered order
	if _, err := svc.TransitionOrderStatus(ctx, ord.ID, empID, "cancel", nil); !errors.Is(err, domain.ErrInvalidOrderStatus) {
		t.Fatalf("expected ErrInvalidOrderStatus on delivered->cancel, got %v", err)
	}

	// CancelOrderForClient forbidden when not creator and not member
	u.members.allowed = false
	if _, err := svc.CancelOrderForClient(ctx, ord.ID, uuid.New()); err == nil {
		t.Fatal("expected forbidden error for non-member client")
	}

	// LoadTodayOrders with assembled order
	plan := domain.NewVisitPlan(empID, time.Now().UTC().Truncate(24*time.Hour))
	u.plans.plan = plan
	ord2, _ := svc.CreateOrder(ctx, CreateOrderDTO{
		WarehouseID: wh.ID, CreatedByID: empID, RetailPointID: rp.ID, Items: []OrderItemInput{{ProductID: prod.ID, Quantity: 1}},
	}, domain.ActorEmployee)
	_, _ = svc.TransitionOrderStatus(ctx, ord2.ID, empID, "confirm", nil)
	_, _ = svc.TransitionOrderStatus(ctx, ord2.ID, empID, "start_assembly", nil)
	_, _ = svc.TransitionOrderStatus(ctx, ord2.ID, empID, "complete_assembly", nil)
	u.orders.items[ord2.ID].PlannedVisitID = &plan.ID

	loaded, err := svc.LoadTodayOrders(ctx, empID)
	if err != nil || len(loaded) != 1 || loaded[0].Status != domain.OrderStatusLoaded {
		t.Fatalf("expected 1 loaded order, got %+v err=%v", loaded, err)
	}

	// B2C release & error cases
	ref := uuid.New()
	if _, err := svc.B2CReleaseStocks(ctx, wh.ID, ref, []B2CSKUItem{{SKU: "SKU-001", Quantity: 1}}); !errors.Is(err, domain.ErrReservationNotFound) {
		t.Fatalf("expected ErrReservationNotFound, got %v", err)
	}
	if _, err := svc.B2CReserveStocks(ctx, wh.ID, ref, []B2CSKUItem{{SKU: "SKU-001", Quantity: 3}}); err != nil {
		t.Fatalf("b2c reserve failed: %v", err)
	}
	if _, err := svc.B2CReleaseStocks(ctx, wh.ID, ref, []B2CSKUItem{{SKU: "SKU-001", Quantity: 3}}); err != nil {
		t.Fatalf("b2c release failed: %v", err)
	}
	// Idempotent release
	if res, err := svc.B2CReleaseStocks(ctx, wh.ID, ref, []B2CSKUItem{{SKU: "SKU-001", Quantity: 3}}); err != nil || res.Status != "success" {
		t.Fatalf("b2c idempotent release failed: %v", err)
	}
	// Commit after release -> invalid state
	if _, err := svc.B2CCommitStocks(ctx, wh.ID, ref, []B2CSKUItem{{SKU: "SKU-001", Quantity: 3}}); !errors.Is(err, domain.ErrInvalidOrderState) {
		t.Fatalf("expected ErrInvalidOrderState on commit after release, got %v", err)
	}
}
