//go:build integration

package postgres

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

func setupIntegrationDB(t *testing.T) (*pgxpool.Pool, uow.Manager) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping Postgres integration test")
	}

	ctx := context.Background()
	pool, err := NewPool(ctx, Config{DSN: dsn, MaxConns: 10})
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	t.Cleanup(pool.Close)

	if err := RunMigrations(ctx, pool); err != nil {
		t.Fatalf("run migrations: %v", err)
	}

	_, err = pool.Exec(ctx, `
		TRUNCATE TABLE
			payment_transactions, payme_keys, notifications, outbox_messages,
			visit_media, visit_debts, visits, visit_plan_items, visit_plans, visit_schedule_rules,
			order_items, orders, stock_transactions, stocks, products, categories, warehouses,
			retail_point_invite_codes, retail_point_members, retail_point_assignments, retail_points,
			employee_devices, employees, clients, media_objects
		RESTART IDENTITY CASCADE
	`)
	if err != nil {
		t.Fatalf("truncate tables: %v", err)
	}

	return pool, NewUnitOfWorkManager(pool)
}

func TestIntegrationAuthAndDevicesRepos(t *testing.T) {
	_, mgr := setupIntegrationDB(t)
	ctx := context.Background()

	emp := domain.NewEmployee("+998901000001", "hash", "Test Admin", domain.EmployeeRoleAdmin)
	emp.IsActive = true
	tgID := int64(555001)
	cl := domain.NewClient("+998901000002", "Test Client", nil, &tgID)
	dev := domain.NewEmployeeDevice(emp.ID, "fcm-token-integration-12345", "android")

	err := mgr.Do(ctx, func(u uow.UnitOfWork) error {
		if err := u.Employees().Add(ctx, emp); err != nil {
			return err
		}
		if err := u.EmployeeDevices().AddOrUpdate(ctx, dev); err != nil {
			return err
		}
		if err := u.Clients().Add(ctx, cl); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatalf("insert auth entities: %v", err)
	}

	err = mgr.Do(ctx, func(u uow.UnitOfWork) error {
		gotEmp, err := u.Employees().GetByPhone(ctx, emp.Phone)
		if err != nil || gotEmp == nil || gotEmp.ID != emp.ID {
			t.Fatalf("GetByPhone failed: %+v err=%v", gotEmp, err)
		}
		devs, err := u.EmployeeDevices().ListByEmployee(ctx, emp.ID)
		if err != nil || len(devs) != 1 {
			t.Fatalf("ListByEmployee failed: %d err=%v", len(devs), err)
		}
		gotCl, err := u.Clients().GetByTelegramChatID(ctx, tgID)
		if err != nil || gotCl == nil || gotCl.ID != cl.ID {
			t.Fatalf("GetByTelegramChatID failed: %+v err=%v", gotCl, err)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("query auth entities: %v", err)
	}
}

func TestIntegrationCatalogStocksAndAdvisoryLockRepos(t *testing.T) {
	_, mgr := setupIntegrationDB(t)
	ctx := context.Background()

	cat := domain.NewCategory("Beverages")
	wh := domain.NewWarehouse("Main WH", nil)
	sku := "INT-SKU-01"
	emp := domain.NewEmployee("+998901000005", "hash", "Admin", domain.EmployeeRoleAdmin)
	media := domain.NewMediaFile("products", "a.jpg", "image/jpeg", 123, emp.ID, nil, nil)
	prod := domain.NewProduct(cat.ID, "Juice", decimal.NewFromInt(15000), &sku, &media.ID, decimal.NewFromFloat(0.5), decimal.NewFromFloat(1.0), 12)
	st, _ := domain.NewStock(wh.ID, prod.ID, 50, 0)
	refID := uuid.New()
	tx := domain.NewStockTransaction(wh.ID, prod.ID, 50, domain.StockTxReceipt, domain.StockRefReceipt, refID, domain.ActorSystem, nil)

	err := mgr.Do(ctx, func(u uow.UnitOfWork) error {
		if err := u.Employees().Add(ctx, emp); err != nil {
			return err
		}
		if err := u.MediaObjects().Add(ctx, media); err != nil {
			return err
		}
		if err := u.Categories().Add(ctx, cat); err != nil {
			return err
		}
		if err := u.Warehouses().Add(ctx, wh); err != nil {
			return err
		}
		if err := u.Products().Add(ctx, prod); err != nil {
			return err
		}
		if err := u.Stocks().Add(ctx, st); err != nil {
			return err
		}
		return u.StockTransactions().Add(ctx, tx)
	})
	if err != nil {
		t.Fatalf("insert catalog/stocks: %v", err)
	}

	err = mgr.Do(ctx, func(u uow.UnitOfWork) error {
		if err := u.StockTransactions().AcquireReferenceLock(ctx, refID); err != nil {
			return err
		}
		locked, err := u.Stocks().GetManyForUpdate(ctx, wh.ID, []uuid.UUID{prod.ID})
		if err != nil || len(locked) != 1 || locked[0].Quantity != 50 {
			t.Fatalf("GetManyForUpdate failed: %+v err=%v", locked, err)
		}
		inv, err := u.Stocks().GetStocksByWarehouse(ctx, wh.ID)
		if err != nil || len(inv) != 1 || inv[0].Name != "Juice" {
			t.Fatalf("GetStocksByWarehouse failed: %+v err=%v", inv, err)
		}
		txs, err := u.StockTransactions().ListByReference(ctx, refID)
		if err != nil || len(txs) != 1 {
			t.Fatalf("ListByReference failed: %d err=%v", len(txs), err)
		}
		prods, err := u.Products().ListBySKUs(ctx, []string{sku})
		if err != nil || len(prods) != 1 {
			t.Fatalf("ListBySKUs failed: %d err=%v", len(prods), err)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("query catalog/stocks: %v", err)
	}
}

func TestIntegrationRetailOrdersPaymentsVisitsRepos(t *testing.T) {
	_, mgr := setupIntegrationDB(t)
	ctx := context.Background()

	emp := domain.NewEmployee("+998901000003", "hash", "Agent", domain.EmployeeRoleAgent)
	cl := domain.NewClient("+998901000004", "Buyer", nil, nil)
	rp, _ := domain.NewRetailPoint("Shop", "Tashkent", domain.ClientTypeB)
	assign := domain.NewRetailPointAssignment(rp.ID, &emp.ID)
	rule := domain.NewVisitScheduleRule(rp.ID, domain.WeekdayMonday)
	invite := domain.NewClientInviteCode(rp.ID, "hash-code", "123456", emp.ID, nil, time.Now().UTC())
	member := domain.NewRetailPointMember(rp.ID, cl.ID)

	cat := domain.NewCategory("Food")
	wh := domain.NewWarehouse("WH-2", nil)
	sku := "INT-SKU-02"
	prod := domain.NewProduct(cat.ID, "Bread", decimal.NewFromInt(5000), &sku, nil, decimal.Zero, decimal.Zero, 1)

	ord := domain.NewOrder(wh.ID, emp.ID, rp.ID, nil)
	item, _ := domain.NewOrderItem(ord.ID, prod.ID, 3, prod.Price, decimal.Zero)
	_ = ord.AddItem(item)

	clientOrd := domain.NewOrder(wh.ID, cl.ID, rp.ID, nil)
	clientOrd.Status = domain.OrderStatusConfirmed

	payTx := domain.NewPaymentTransaction(ord.ID, domain.PaymentProviderPayme, "ext-1", 1500000, domain.PaymeStateCreated, time.Now().UnixMilli())
	outMsg := domain.NewOutboxMessage("order.created", domain.AggregateOrder, ord.ID, map[string]any{"order_id": ord.ID.String()}, time.Now().UTC())
	notif := domain.NewNotification(emp.ID, "Order", "New order", "order.created", nil)

	plan := domain.NewVisitPlan(emp.ID, time.Now().UTC().Truncate(24*time.Hour))
	planItem, _ := domain.NewVisitPlanItem(plan.ID, rp.ID, 1)
	visit := domain.NewVisit(emp.ID, rp.ID)
	debt, _ := domain.NewVisitDebt(visit.ID, decimal.NewFromInt(10000), nil)
	media := domain.NewMediaFile("visits", "v.jpg", "image/jpeg", 10, emp.ID, nil, nil)
	vMedia := domain.NewVisitMedia(visit.ID, media.ID)

	err := mgr.Do(ctx, func(u uow.UnitOfWork) error {
		for _, fn := range []func() error{
			func() error { return u.Employees().Add(ctx, emp) },
			func() error { return u.Clients().Add(ctx, cl) },
			func() error { return u.RetailPoints().Add(ctx, rp) },
			func() error { return u.RetailPointAssignments().Add(ctx, assign) },
			func() error { return u.VisitScheduleRules().Add(ctx, rule) },
			func() error { return u.InviteCodes().Add(ctx, invite) },
			func() error { return u.RetailPointMembers().Add(ctx, member) },
			func() error { return u.Categories().Add(ctx, cat) },
			func() error { return u.Warehouses().Add(ctx, wh) },
			func() error { return u.Products().Add(ctx, prod) },
			func() error { return u.Orders().Add(ctx, ord) },
			func() error { return u.Orders().Add(ctx, clientOrd) },
			func() error { return u.OrderItems().Add(ctx, item) },
			func() error { return u.Payments().Add(ctx, payTx) },
			func() error { return u.Outbox().Add(ctx, outMsg) },
			func() error { return u.Notifications().Add(ctx, notif) },
			func() error { return u.VisitPlans().Add(ctx, plan) },
			func() error { return u.VisitPlanItems().AddMany(ctx, []*domain.VisitPlanItem{planItem}) },
			func() error { return u.Visits().Add(ctx, visit) },
			func() error { return u.VisitDebts().Add(ctx, debt) },
			func() error { return u.MediaObjects().Add(ctx, media) },
			func() error { return u.VisitMedia().Add(ctx, vMedia) },
		} {
			if err := fn(); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("insert full graph: %v", err)
	}

	err = mgr.Do(ctx, func(u uow.UnitOfWork) error {
		if list, err := u.RetailPoints().ListByEmployeeAndWeekday(ctx, emp.ID, domain.WeekdayMonday, true); err != nil || len(list) != 1 {
			t.Fatalf("ListByEmployeeAndWeekday failed: %d err=%v", len(list), err)
		}
		if hydrated, err := u.Orders().GetByIDHydrated(ctx, ord.ID); err != nil || hydrated == nil || len(hydrated.Items) != 1 {
			t.Fatalf("GetByIDHydrated failed: %+v err=%v", hydrated, err)
		} else if hydrated.CreatedBy == nil || hydrated.CreatedBy.ID != emp.ID || hydrated.CreatedBy.FullName != emp.FullName {
			t.Fatalf("expected employee as order creator, got %+v", hydrated.CreatedBy)
		}
		if hydrated, err := u.Orders().GetByIDHydrated(ctx, clientOrd.ID); err != nil || hydrated == nil {
			t.Fatalf("GetByIDHydrated for client order failed: %+v err=%v", hydrated, err)
		} else if hydrated.CreatedBy == nil || hydrated.CreatedBy.ID != cl.ID || hydrated.CreatedBy.FullName != cl.FullName {
			t.Fatalf("expected client as order creator, got %+v", hydrated.CreatedBy)
		}
		if exists, err := u.Orders().ExistsByCreator(ctx, cl.ID); err != nil || !exists {
			t.Fatalf("ExistsByCreator for client with orders: got %v err=%v", exists, err)
		}
		if exists, err := u.Orders().ExistsByCreator(ctx, uuid.New()); err != nil || exists {
			t.Fatalf("ExistsByCreator for unknown creator: got %v err=%v", exists, err)
		}
		if counts, err := u.Orders().GetCountsByStatus(ctx); err != nil || counts[domain.OrderStatusPending] != 1 {
			t.Fatalf("GetCountsByStatus failed: %+v err=%v", counts, err)
		}
		if gotPay, err := u.Payments().GetByProviderExternalIDForUpdate(ctx, domain.PaymentProviderPayme, "ext-1"); err != nil || gotPay == nil {
			t.Fatalf("GetByProviderExternalIDForUpdate failed: %+v err=%v", gotPay, err)
		}
		if pending, err := u.Outbox().ListUnprocessed(ctx, 10); err != nil || len(pending) != 1 {
			t.Fatalf("ListUnprocessed failed: %d err=%v", len(pending), err)
		}
		if _, err := u.SalesReports().GetAgentDailyReport(ctx, &emp.ID, time.Now().Add(-24*time.Hour), time.Now().Add(24*time.Hour)); err != nil {
			t.Fatalf("GetAgentDailyReport failed: %v", err)
		}
		if unread, err := u.Notifications().CountUnreadByEmployee(ctx, emp.ID); err != nil || unread != 1 {
			t.Fatalf("CountUnreadByEmployee failed: %d err=%v", unread, err)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("verify queries: %v", err)
	}
}
