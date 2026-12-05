package analytics

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type memNotifRepo struct {
	uow.NotificationRepository
	items map[uuid.UUID]*domain.Notification
}

func (r *memNotifRepo) Add(_ context.Context, n *domain.Notification) error {
	r.items[n.ID] = n
	return nil
}
func (r *memNotifRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.Notification, error) {
	return r.items[id], nil
}
func (r *memNotifRepo) ListByEmployee(_ context.Context, empID uuid.UUID, onlyUnread bool, _, _ int) ([]*domain.Notification, error) {
	var out []*domain.Notification
	for _, n := range r.items {
		if n.EmployeeID == empID && (!onlyUnread || !n.IsRead) {
			out = append(out, n)
		}
	}
	return out, nil
}
func (r *memNotifRepo) CountUnreadByEmployee(_ context.Context, empID uuid.UUID) (int, error) {
	cnt := 0
	for _, n := range r.items {
		if n.EmployeeID == empID && !n.IsRead {
			cnt++
		}
	}
	return cnt, nil
}
func (r *memNotifRepo) Update(_ context.Context, n *domain.Notification) error {
	r.items[n.ID] = n
	return nil
}
func (r *memNotifRepo) MarkAllAsRead(_ context.Context, empID uuid.UUID) error {
	for _, n := range r.items {
		if n.EmployeeID == empID {
			n.MarkAsRead()
		}
	}
	return nil
}
func (r *memNotifRepo) Delete(_ context.Context, id uuid.UUID) error {
	delete(r.items, id)
	return nil
}

type memVisitsStub struct{ uow.VisitRepository }

func (r *memVisitsStub) CountCompletedByPlan(_ context.Context, _, _ uuid.UUID) (int, error) {
	return 3, nil
}

type memOrdersStub struct{ uow.OrderRepository }

func (r *memOrdersStub) GetStatisticsByEmployeeAndDate(_ context.Context, _ uuid.UUID, _ time.Time) (int, decimal.Decimal, error) {
	return 4, decimal.NewFromInt(250000), nil
}

type memDebtsStub struct{ uow.VisitDebtRepository }

func (r *memDebtsStub) CountByEmployeeAndDate(_ context.Context, _ uuid.UUID, _ time.Time) (int, error) {
	return 2, nil
}

type memPlansStub struct{ uow.VisitPlanRepository }

func (r *memPlansStub) GetByEmployeeAndDate(_ context.Context, empID uuid.UUID, dt time.Time) (*domain.VisitPlan, error) {
	p := domain.NewVisitPlan(empID, dt)
	it1, _ := domain.NewVisitPlanItem(p.ID, uuid.New(), 1)
	it2, _ := domain.NewVisitPlanItem(p.ID, uuid.New(), 2)
	it3, _ := domain.NewVisitPlanItem(p.ID, uuid.New(), 3)
	p.Items = []*domain.VisitPlanItem{it1, it2, it3}
	return p, nil
}

type memReportsStub struct{ uow.SalesReportRepository }

func (r *memReportsStub) GetAgentDailyReport(_ context.Context, _ *uuid.UUID, _, _ time.Time) (*domain.DailyReport, error) {
	return &domain.DailyReport{
		ACBCount:    4,
		TotalAmount: decimal.NewFromInt(250000),
	}, nil
}

type memPlanItemsStub struct{ uow.VisitPlanItemRepository }

func (r *memPlanItemsStub) CountByPlanID(_ context.Context, _ uuid.UUID) (int, error) {
	return 3, nil
}

type fakeAnUOW struct {
	uow.UnitOfWork
	notifs    *memNotifRepo
	visits    *memVisitsStub
	orders    *memOrdersStub
	debts     *memDebtsStub
	plans     *memPlansStub
	planItems *memPlanItemsStub
	reports   *memReportsStub
}

func (f *fakeAnUOW) Notifications() uow.NotificationRepository { return f.notifs }
func (f *fakeAnUOW) Visits() uow.VisitRepository               { return f.visits }
func (f *fakeAnUOW) Orders() uow.OrderRepository               { return f.orders }
func (f *fakeAnUOW) VisitDebts() uow.VisitDebtRepository       { return f.debts }
func (f *fakeAnUOW) VisitPlans() uow.VisitPlanRepository       { return f.plans }
func (f *fakeAnUOW) VisitPlanItems() uow.VisitPlanItemRepository {
	return f.planItems
}
func (f *fakeAnUOW) SalesReports() uow.SalesReportRepository { return f.reports }

type fakeAnMgr struct{ u *fakeAnUOW }

func (m *fakeAnMgr) Do(_ context.Context, fn func(uow.UnitOfWork) error) error { return fn(m.u) }

func TestAnalyticsAndNotificationsService(t *testing.T) {
	u := &fakeAnUOW{
		notifs:    &memNotifRepo{items: map[uuid.UUID]*domain.Notification{}},
		visits:    &memVisitsStub{},
		orders:    &memOrdersStub{},
		debts:     &memDebtsStub{},
		plans:     &memPlansStub{},
		planItems: &memPlanItemsStub{},
		reports:   &memReportsStub{},
	}
	svc := NewService(&fakeAnMgr{u: u}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx := context.Background()
	empID := uuid.New()

	n, err := svc.CreateNotification(ctx, empID, "Title", "Body", "order", nil)
	if err != nil {
		t.Fatalf("create notification failed: %v", err)
	}
	cnt, err := svc.CountUnreadNotifications(ctx, empID)
	if err != nil || cnt != 1 {
		t.Fatalf("expected 1 unread, got %d err=%v", cnt, err)
	}
	if _, err := svc.MarkNotificationAsRead(ctx, n.ID, empID); err != nil {
		t.Fatalf("mark read failed: %v", err)
	}
	cnt, _ = svc.CountUnreadNotifications(ctx, empID)
	if cnt != 0 {
		t.Fatalf("expected 0 unread, got %d", cnt)
	}

	dash, err := svc.GetEmployeeDashboard(ctx, empID)
	if err != nil || dash.CompletedPoints != 3 || dash.OrdersCount != 4 {
		t.Fatalf("unexpected dashboard: %+v err=%v", dash, err)
	}

	rep, err := svc.GetAgentDailyReport(ctx, &empID, time.Now().Add(-24*time.Hour), time.Now())
	if err != nil || rep.ACBCount != 4 {
		t.Fatalf("unexpected report: %+v err=%v", rep, err)
	}
}
