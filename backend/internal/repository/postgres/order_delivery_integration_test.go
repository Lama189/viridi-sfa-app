//go:build integration

package postgres

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/catalog"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/orders"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/visits"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/shopspring/decimal"
)

// The order goes through confirm and deliver without a visit id, as an agent does it from the app.
func TestIntegrationOrderDeliveryPlanning(t *testing.T) {
	pool, mgr := setupIntegrationDB(t)
	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	emp := domain.NewEmployee("+998901000020", "hash", "Agent", domain.EmployeeRoleAgent)
	rp, _ := domain.NewRetailPoint("Shop", "Tashkent", domain.ClientTypeB)
	wh := domain.NewWarehouse("WH", nil)
	cat := domain.NewCategory("Water")
	sku := "SKU-D"
	prod := domain.NewProduct(cat.ID, "Water", decimal.NewFromInt(1000), &sku, nil, decimal.NewFromInt(1), decimal.NewFromInt(1), 1)
	stock, _ := domain.NewStock(wh.ID, prod.ID, 10, 0)

	today := time.Now().UTC().Truncate(24 * time.Hour)
	donePlan := domain.NewVisitPlan(emp.ID, today.AddDate(0, 0, 1))
	doneItem, _ := domain.NewVisitPlanItem(donePlan.ID, rp.ID, 1)
	doneItem.Status = domain.VisitPlanItemCompleted
	nextPlan := domain.NewVisitPlan(emp.ID, today.AddDate(0, 0, 2))
	nextItem, _ := domain.NewVisitPlanItem(nextPlan.ID, rp.ID, 1)

	visit := domain.NewVisit(emp.ID, rp.ID)
	if err := visit.Start(); err != nil {
		t.Fatal(err)
	}

	err := mgr.Do(ctx, func(u uow.UnitOfWork) error {
		for _, step := range []func() error{
			func() error { return u.Employees().Add(ctx, emp) },
			func() error { return u.RetailPoints().AddMany(ctx, []*domain.RetailPoint{rp}) },
			func() error {
				return u.RetailPointAssignments().Add(ctx, domain.NewRetailPointAssignment(rp.ID, &emp.ID))
			},
			func() error { return u.Warehouses().Add(ctx, wh) },
			func() error { return u.Categories().Add(ctx, cat) },
			func() error { return u.Products().Add(ctx, prod) },
			func() error { return u.Stocks().Add(ctx, stock) },
			func() error { return u.VisitPlans().Add(ctx, donePlan) },
			func() error { return u.VisitPlans().Add(ctx, nextPlan) },
			func() error { return u.VisitPlanItems().AddMany(ctx, []*domain.VisitPlanItem{doneItem, nextItem}) },
			func() error { return u.Visits().Add(ctx, visit) },
		} {
			if err := step(); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("insert data: %v", err)
	}

	svc := orders.NewService(mgr, catalog.NewService(mgr, nil, logger), 1, logger)
	created, err := svc.CreateOrder(ctx, orders.CreateOrderDTO{
		WarehouseID: wh.ID, CreatedByID: emp.ID, RetailPointID: rp.ID,
		Items: []orders.OrderItemInput{{ProductID: prod.ID, Quantity: 1}},
	}, domain.ActorEmployee)
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	if _, err := svc.TransitionOrderStatus(ctx, created.ID, emp.ID, "confirm", nil); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	stored, err := svc.GetOrder(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.PlannedVisitID == nil || *stored.PlannedVisitID != nextPlan.ID {
		t.Fatalf("expected plan %s, got %v", nextPlan.ID, stored.PlannedVisitID)
	}
	var events int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM outbox_messages WHERE event_type = 'order.planned'`).Scan(&events); err != nil || events != 1 {
		t.Fatalf("expected one order.planned event, got %d (%v)", events, err)
	}

	if _, err := svc.TransitionOrderStatus(ctx, created.ID, emp.ID, "deliver", nil); err != nil {
		t.Fatalf("deliver: %v", err)
	}
	details, err := visits.NewService(mgr, nil, nil, 1, logger).GetVisitDetails(ctx, visit.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(details.DeliveryOrders) != 1 || details.DeliveryOrders[0].ID != created.ID {
		t.Fatalf("delivered order is missing from the visit: %+v", details.DeliveryOrders)
	}
}
