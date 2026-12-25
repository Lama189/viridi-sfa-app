//go:build integration

package postgres

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/retail"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/visits"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func mustDo(t *testing.T, mgr uow.Manager, fn func(uow.UnitOfWork) error) {
	t.Helper()
	if err := mgr.Do(context.Background(), fn); err != nil {
		t.Fatal(err)
	}
}

func TestIntegrationReportDashboardAndDebts(t *testing.T) {
	_, mgr := setupIntegrationDB(t)
	ctx := context.Background()

	visitor := domain.NewEmployee("+998901000031", "hash", "Visitor", domain.EmployeeRoleAgent)
	assigned := domain.NewEmployee("+998901000032", "hash", "Assigned", domain.EmployeeRoleAgent)
	rp, _ := domain.NewRetailPoint("Shop", "Tashkent", domain.ClientTypeB)
	wh := domain.NewWarehouse("WH", nil)
	cat := domain.NewCategory("Water")
	product := domain.NewProduct(cat.ID, "Water 1L", decimal.NewFromInt(100), nil, nil, decimal.NewFromInt(1), decimal.NewFromInt(1), 3)

	day := domain.BusinessDay(time.Now())
	started := day.Add(time.Hour)
	visit := domain.NewVisit(visitor.ID, rp.ID)
	visit.StartedAt = &started
	plan := domain.NewVisitPlan(assigned.ID, day.AddDate(0, 0, 1))
	debt, _ := domain.NewVisitDebt(visit.ID, decimal.NewFromInt(700), nil)

	mustDo(t, mgr, func(u uow.UnitOfWork) error {
		for _, step := range []func() error{
			func() error { return u.Employees().Add(ctx, visitor) },
			func() error { return u.Employees().Add(ctx, assigned) },
			func() error { return u.RetailPoints().Add(ctx, rp) },
			func() error {
				return u.RetailPointAssignments().Add(ctx, domain.NewRetailPointAssignment(rp.ID, &assigned.ID))
			},
			func() error { return u.Warehouses().Add(ctx, wh) },
			func() error { return u.Categories().Add(ctx, cat) },
			func() error { return u.Products().Add(ctx, product) },
			func() error { return u.Visits().Add(ctx, visit) },
			func() error { return u.VisitPlans().Add(ctx, plan) },
			func() error { return u.VisitDebts().Add(ctx, debt) },
		} {
			if err := step(); err != nil {
				return err
			}
		}
		add := func(status domain.OrderStatus, planned, actual *uuid.UUID, qty int) error {
			o := domain.NewOrder(wh.ID, visitor.ID, rp.ID, nil)
			o.Status, o.PlannedVisitID, o.ActualVisitID = status, planned, actual
			o.TotalAmount = decimal.NewFromInt(int64(100 * qty))
			if err := u.Orders().Add(ctx, o); err != nil {
				return err
			}
			item, err := domain.NewOrderItem(o.ID, product.ID, qty, product.Price, decimal.NewFromInt(int64(qty)))
			if err != nil {
				return err
			}
			return u.OrderItems().Add(ctx, item)
		}
		for _, err := range []error{
			add(domain.OrderStatusDelivered, &plan.ID, &visit.ID, 4),
			add(domain.OrderStatusConfirmed, &plan.ID, nil, 2),
			add(domain.OrderStatusPending, nil, &visit.ID, 50),
			add(domain.OrderStatusCancelled, nil, &visit.ID, 50),
			add(domain.OrderStatusConfirmed, nil, nil, 50),
		} {
			if err != nil {
				return err
			}
		}
		return nil
	})

	mustDo(t, mgr, func(u uow.UnitOfWork) error {
		for _, tc := range []struct {
			name   string
			agent  *uuid.UUID
			offset int
			pcs    int
		}{
			{"visit day of the visitor", &visitor.ID, 0, 4},
			{"visit day of the assigned agent", &assigned.ID, 0, 0},
			{"plan day of the assigned agent", &assigned.ID, 1, 2},
			{"visit day of everyone", nil, 0, 4},
		} {
			from := day.AddDate(0, 0, tc.offset)
			report, err := u.SalesReports().GetAgentDailyReport(ctx, tc.agent, from, from.AddDate(0, 0, 1).Add(-time.Microsecond))
			if err != nil {
				return err
			}
			if report.TotalQuantityPcs != tc.pcs || !report.TotalAmount.Equal(decimal.NewFromInt(int64(tc.pcs*100))) {
				t.Errorf("%s: got %d pcs, amount %s", tc.name, report.TotalQuantityPcs, report.TotalAmount)
			}
		}

		if _, amount, err := u.Orders().GetStatisticsByEmployeeAndDate(ctx, visitor.ID, day); err != nil || amount.IsZero() {
			t.Errorf("visitor statistics: %s err=%v", amount, err)
		}
		if count, _, err := u.Orders().GetStatisticsByEmployeeAndDate(ctx, assigned.ID, day); err != nil || count != 0 {
			t.Errorf("assigned agent statistics: %d err=%v", count, err)
		}

		points, err := u.RetailPoints().ListPaginated(ctx, true, 10, 0)
		if err != nil || len(points) != 1 || !points[0].TotalDebt.Equal(debt.Amount) {
			t.Errorf("list debt: %+v err=%v", points, err)
		}
		point, err := u.RetailPoints().GetByID(ctx, rp.ID)
		if err != nil || !point.TotalDebt.Equal(debt.Amount) {
			t.Errorf("card debt: %+v err=%v", point, err)
		}
		return nil
	})
}

type singleCluster struct{}

func (singleCluster) BuildClusters(_ context.Context, points []*domain.RetailPoint, _ int) ([]*domain.TerritoryCluster, error) {
	return []*domain.TerritoryCluster{{ID: uuid.New(), RetailPoints: points}}, nil
}

func TestIntegrationGenerateRoutesRebuildsPlans(t *testing.T) {
	_, mgr := setupIntegrationDB(t)
	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	agent := domain.NewEmployee("+998901000041", "hash", "Agent", domain.EmployeeRoleAgent)
	kept, _ := domain.NewRetailPoint("Kept", "A", domain.ClientTypeB)
	dropped, _ := domain.NewRetailPoint("Dropped", "B", domain.ClientTypeB)
	wh := domain.NewWarehouse("WH", nil)
	order := domain.NewOrder(wh.ID, agent.ID, dropped.ID, nil)
	mustDo(t, mgr, func(u uow.UnitOfWork) error {
		if err := u.Employees().Add(ctx, agent); err != nil {
			return err
		}
		if err := u.RetailPoints().AddMany(ctx, []*domain.RetailPoint{kept, dropped}); err != nil {
			return err
		}
		for _, p := range []*domain.RetailPoint{kept, dropped} {
			if err := u.VisitScheduleRules().Add(ctx, domain.NewVisitScheduleRule(p.ID, domain.Weekday(0))); err != nil {
				return err
			}
		}
		if err := u.Warehouses().Add(ctx, wh); err != nil {
			return err
		}
		return u.Orders().Add(ctx, order)
	})

	svc := visits.NewService(mgr, singleCluster{}, retail.NewService(mgr, nil, logger), 1, logger)
	check := func(wantPoints int, wantPlanned bool) {
		t.Helper()
		if err := svc.GenerateRoutes(ctx, domain.RouteStartNextWeek); err != nil {
			t.Fatal(err)
		}
		mustDo(t, mgr, func(u uow.UnitOfWork) error {
			plans, err := u.VisitPlans().ListByEmployee(ctx, agent.ID)
			if err != nil {
				return err
			}
			total := 0
			for _, p := range plans {
				total += len(p.Items)
			}
			if len(plans) != 7 || total != wantPoints {
				t.Errorf("got %d plans with %d points, want 7 with %d", len(plans), total, wantPoints)
			}
			o, err := u.Orders().GetByID(ctx, order.ID)
			if err != nil {
				return err
			}
			if (o.PlannedVisitID != nil) != wantPlanned {
				t.Errorf("planned visit %v, want planned=%v", o.PlannedVisitID, wantPlanned)
			}
			return nil
		})
	}

	check(2, true)
	mustDo(t, mgr, func(u uow.UnitOfWork) error {
		return u.VisitScheduleRules().ReplaceForRetailPoint(ctx, dropped.ID, nil)
	})
	check(1, false)
}
