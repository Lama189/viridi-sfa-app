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
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Every order response must carry the nested data the app parses.
func TestIntegrationOrderResponsesAreHydrated(t *testing.T) {
	_, mgr := setupIntegrationDB(t)
	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	emp := domain.NewEmployee("+998901000030", "hash", "Agent", domain.EmployeeRoleAgent)
	client := domain.NewClient("+998901000031", "Client", nil, nil)
	rp, _ := domain.NewRetailPoint("Shop", "Tashkent", domain.ClientTypeB)
	wh := domain.NewWarehouse("WH", nil)
	cat := domain.NewCategory("Water")
	skuA, skuB := "SKU-A", "SKU-B"
	prodA := domain.NewProduct(cat.ID, "A water", decimal.NewFromInt(1000), &skuA, nil, decimal.NewFromInt(1), decimal.NewFromInt(1), 1)
	prodB := domain.NewProduct(cat.ID, "B water", decimal.NewFromInt(2000), &skuB, nil, decimal.NewFromInt(1), decimal.NewFromInt(1), 1)
	plan := domain.NewVisitPlan(emp.ID, time.Now().UTC().Truncate(24*time.Hour))

	err := mgr.Do(ctx, func(u uow.UnitOfWork) error {
		for _, step := range []func() error{
			func() error { return u.Employees().Add(ctx, emp) },
			func() error { return u.Clients().Add(ctx, client) },
			func() error { return u.RetailPoints().AddMany(ctx, []*domain.RetailPoint{rp}) },
			func() error {
				return u.RetailPointMembers().Add(ctx, domain.NewRetailPointMember(rp.ID, client.ID))
			},
			func() error { return u.Warehouses().Add(ctx, wh) },
			func() error { return u.Categories().Add(ctx, cat) },
			func() error { return u.VisitPlans().Add(ctx, plan) },
		} {
			if err := step(); err != nil {
				return err
			}
		}
		for _, p := range []*domain.Product{prodA, prodB} {
			if err := u.Products().Add(ctx, p); err != nil {
				return err
			}
			stock, _ := domain.NewStock(wh.ID, p.ID, 10, 0)
			if err := u.Stocks().Add(ctx, stock); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("insert data: %v", err)
	}

	itemsCount := map[uuid.UUID]int{}
	check := func(source string, o *orders.OrderOutputDTO, creator string) {
		t.Helper()
		if o.RetailPoint == nil || o.RetailPoint.Name != rp.Name || o.RetailPoint.Address != rp.Address {
			t.Fatalf("%s: retail_point %+v", source, o.RetailPoint)
		}
		if o.Warehouse == nil || o.Warehouse.Name != wh.Name {
			t.Fatalf("%s: warehouse %+v", source, o.Warehouse)
		}
		if o.CreatedBy == nil || o.CreatedBy.FullName != creator {
			t.Fatalf("%s: created_by %+v, want %s", source, o.CreatedBy, creator)
		}
		if len(o.Items) != itemsCount[o.ID] {
			t.Fatalf("%s: got %d items, want %d", source, len(o.Items), itemsCount[o.ID])
		}
		for _, it := range o.Items {
			if it.OrderID != o.ID || it.Product == nil || it.Product.ID != it.ProductID || it.Product.Name == "" {
				t.Fatalf("%s: item %+v", source, it)
			}
		}
	}

	svc := orders.NewService(mgr, catalog.NewService(mgr, nil, logger), 1, logger)
	byEmployee, err := svc.CreateOrder(ctx, orders.CreateOrderDTO{
		WarehouseID: wh.ID, CreatedByID: emp.ID, RetailPointID: rp.ID,
		Items: []orders.OrderItemInput{{ProductID: prodA.ID, Quantity: 1}, {ProductID: prodB.ID, Quantity: 2}},
	}, domain.ActorEmployee)
	if err != nil {
		t.Fatal(err)
	}
	itemsCount[byEmployee.ID] = 2
	check("create by employee", byEmployee, emp.FullName)

	byClient, err := svc.CreateOrder(ctx, orders.CreateOrderDTO{
		WarehouseID: wh.ID, CreatedByID: client.ID, RetailPointID: rp.ID,
		Items: []orders.OrderItemInput{{ProductID: prodA.ID, Quantity: 1}},
	}, domain.ActorClient)
	if err != nil {
		t.Fatal(err)
	}
	itemsCount[byClient.ID] = 1
	check("create by client", byClient, client.FullName)

	creators := map[uuid.UUID]string{byEmployee.ID: emp.FullName, byClient.ID: client.FullName}
	for _, tc := range []struct {
		name string
		want int
		list func() ([]*orders.OrderOutputDTO, error)
	}{
		{"all", 2, func() ([]*orders.OrderOutputDTO, error) { return svc.ListOrders(ctx, nil, 50, 0) }},
		{"pending only", 2, func() ([]*orders.OrderOutputDTO, error) {
			return svc.ListOrders(ctx, []domain.OrderStatus{domain.OrderStatusPending}, 50, 0)
		}},
		{"delivered only", 0, func() ([]*orders.OrderOutputDTO, error) {
			return svc.ListOrders(ctx, []domain.OrderStatus{domain.OrderStatusDelivered}, 50, 0)
		}},
		{"by client", 1, func() ([]*orders.OrderOutputDTO, error) { return svc.ListOrdersByClient(ctx, client.ID, nil) }},
		{"by retail point", 2, func() ([]*orders.OrderOutputDTO, error) { return svc.ListOrdersByRetailPoint(ctx, rp.ID, nil) }},
		{"by client retail point", 2, func() ([]*orders.OrderOutputDTO, error) {
			return svc.ListOrdersByClientRetailPoint(ctx, client.ID, nil)
		}},
	} {
		list, err := tc.list()
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if len(list) != tc.want {
			t.Fatalf("%s: got %d orders, want %d", tc.name, len(list), tc.want)
		}
		for _, o := range list {
			check(tc.name, o, creators[o.ID])
		}
	}

	// The retail point has no assigned agent, its orders must be counted anyway.
	counts, err := svc.GetCountsByStatus(ctx)
	if err != nil || counts[domain.OrderStatusPending] != 2 || len(counts) != 8 {
		t.Fatalf("counters: %v, %v", counts, err)
	}

	if _, err := svc.TransitionOrderStatus(ctx, byClient.ID, emp.ID, "confirm", &plan.ID); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"start_assembly", "complete_assembly"} {
		if _, err := svc.TransitionOrderStatus(ctx, byClient.ID, emp.ID, action, nil); err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := svc.LoadTodayOrders(ctx, emp.ID)
	if err != nil || len(loaded) != 1 {
		t.Fatalf("load today: %d orders, %v", len(loaded), err)
	}
	check("load today", loaded[0], client.FullName)
	if loaded[0].DeliveryAgentName == nil || *loaded[0].DeliveryAgentName != emp.FullName || loaded[0].PlannedDeliveryDate == nil {
		t.Fatalf("delivery plan is missing: %+v", loaded[0])
	}
}
