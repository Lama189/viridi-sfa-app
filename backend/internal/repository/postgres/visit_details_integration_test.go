//go:build integration

package postgres

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/visits"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
)

func TestIntegrationVisitDetailsOrders(t *testing.T) {
	_, mgr := setupIntegrationDB(t)
	ctx := context.Background()

	emp := domain.NewEmployee("+998901000010", "hash", "Agent", domain.EmployeeRoleAgent)
	rp, _ := domain.NewRetailPoint("Shop", "Tashkent", domain.ClientTypeB)
	otherRP, _ := domain.NewRetailPoint("Other", "Samarkand", domain.ClientTypeB)
	wh := domain.NewWarehouse("WH", nil)
	visit := domain.NewVisit(emp.ID, rp.ID)
	if err := visit.Start(); err != nil {
		t.Fatal(err)
	}
	earlier := domain.NewVisit(emp.ID, rp.ID)
	plan := domain.NewVisitPlan(emp.ID, visit.StartedAt.Truncate(24*time.Hour))

	newOrder := func(point uuid.UUID, status domain.OrderStatus, source, planned, actual *uuid.UUID) *domain.Order {
		o := domain.NewOrder(wh.ID, emp.ID, point, source)
		o.Status = status
		o.PlannedVisitID = planned
		o.ActualVisitID = actual
		return o
	}
	created := newOrder(rp.ID, domain.OrderStatusPending, &visit.ID, nil, nil)
	planned := newOrder(rp.ID, domain.OrderStatusLoaded, nil, &plan.ID, nil)
	deliveredHere := newOrder(rp.ID, domain.OrderStatusDelivered, nil, &plan.ID, &visit.ID)
	deliveredHereUnplanned := newOrder(rp.ID, domain.OrderStatusDelivered, nil, nil, &visit.ID)
	active := newOrder(rp.ID, domain.OrderStatusConfirmed, nil, nil, nil)
	deliveredEarlier := newOrder(rp.ID, domain.OrderStatusDelivered, nil, &plan.ID, &earlier.ID)
	cancelled := newOrder(rp.ID, domain.OrderStatusCancelled, nil, nil, nil)
	otherPoint := newOrder(otherRP.ID, domain.OrderStatusLoaded, nil, &plan.ID, nil)

	err := mgr.Do(ctx, func(u uow.UnitOfWork) error {
		if err := u.Employees().Add(ctx, emp); err != nil {
			return err
		}
		if err := u.RetailPoints().AddMany(ctx, []*domain.RetailPoint{rp, otherRP}); err != nil {
			return err
		}
		if err := u.Warehouses().Add(ctx, wh); err != nil {
			return err
		}
		if err := u.VisitPlans().Add(ctx, plan); err != nil {
			return err
		}
		for _, v := range []*domain.Visit{visit, earlier} {
			if err := u.Visits().Add(ctx, v); err != nil {
				return err
			}
		}
		for _, o := range []*domain.Order{created, planned, deliveredHere, deliveredHereUnplanned, active, deliveredEarlier, cancelled, otherPoint} {
			if err := u.Orders().Add(ctx, o); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("insert data: %v", err)
	}

	svc := visits.NewService(mgr, nil, nil, 1, slog.New(slog.NewTextHandler(io.Discard, nil)))
	details, err := svc.GetVisitDetails(ctx, visit.ID)
	if err != nil {
		t.Fatalf("GetVisitDetails: %v", err)
	}

	raw, err := json.Marshal(details)
	if err != nil {
		t.Fatal(err)
	}
	type orderRef struct {
		ID uuid.UUID `json:"id"`
	}
	var got struct {
		ID     uuid.UUID          `json:"id"`
		Status domain.VisitStatus `json:"status"`
		Visit  struct {
			ID uuid.UUID `json:"id"`
		} `json:"visit"`
		Created  []orderRef `json:"created_orders"`
		Delivery []orderRef `json:"delivery_orders"`
		Active   []orderRef `json:"active_point_orders"`
		Orders   []orderRef `json:"orders"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.ID != visit.ID || got.Visit.ID != visit.ID || got.Status != domain.VisitStatusInProgress {
		t.Fatalf("unexpected visit fields: %s", raw)
	}

	assertOrders := func(field string, got []orderRef, want ...*domain.Order) {
		t.Helper()
		ids := make(map[uuid.UUID]bool, len(got))
		for _, o := range got {
			ids[o.ID] = true
		}
		if len(got) != len(want) {
			t.Fatalf("%s: expected %d orders, got %d", field, len(want), len(got))
		}
		for _, o := range want {
			if !ids[o.ID] {
				t.Fatalf("%s: order in status %s is missing", field, o.Status)
			}
		}
	}
	assertOrders("created_orders", got.Created, created)
	assertOrders("orders", got.Orders, created)
	assertOrders("delivery_orders", got.Delivery, planned, deliveredHere, deliveredHereUnplanned)
	assertOrders("active_point_orders", got.Active, active)

	emptyDetails, err := svc.GetVisitDetails(ctx, earlier.ID)
	if err != nil {
		t.Fatal(err)
	}
	if emptyDetails.CreatedOrders == nil || len(emptyDetails.CreatedOrders) != 0 {
		t.Fatalf("expected empty created_orders list, got %v", emptyDetails.CreatedOrders)
	}
}
