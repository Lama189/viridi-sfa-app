package visits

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

type memVisRepo struct {
	uow.VisitRepository
	items map[uuid.UUID]*domain.Visit
}

func (r *memVisRepo) Add(_ context.Context, v *domain.Visit) error { r.items[v.ID] = v; return nil }
func (r *memVisRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.Visit, error) {
	return r.items[id], nil
}
func (r *memVisRepo) GetActiveByEmployee(_ context.Context, empID uuid.UUID) (*domain.Visit, error) {
	for _, v := range r.items {
		if v.EmployeeID == empID && v.Status == domain.VisitStatusInProgress {
			return v, nil
		}
	}
	return nil, nil
}
func (r *memVisRepo) Update(_ context.Context, v *domain.Visit) error { r.items[v.ID] = v; return nil }
func (r *memVisRepo) ListByEmployee(_ context.Context, empID uuid.UUID, activeOnly bool, _ int) ([]*domain.Visit, error) {
	var out []*domain.Visit
	for _, v := range r.items {
		if v.EmployeeID == empID && (!activeOnly || v.Status == domain.VisitStatusInProgress) {
			out = append(out, v)
		}
	}
	return out, nil
}

type memVisDebtRepo struct {
	uow.VisitDebtRepository
	items map[uuid.UUID]*domain.VisitDebt
}

func (r *memVisDebtRepo) Add(_ context.Context, d *domain.VisitDebt) error {
	r.items[d.ID] = d
	return nil
}
func (r *memVisDebtRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.VisitDebt, error) {
	return r.items[id], nil
}
func (r *memVisDebtRepo) ListByRetailPoint(_ context.Context, _ uuid.UUID) ([]*domain.VisitDebt, error) {
	var out []*domain.VisitDebt
	for _, d := range r.items {
		out = append(out, d)
	}
	return out, nil
}
func (r *memVisDebtRepo) Update(_ context.Context, d *domain.VisitDebt) error {
	r.items[d.ID] = d
	return nil
}
func (r *memVisDebtRepo) Delete(_ context.Context, id uuid.UUID) error {
	delete(r.items, id)
	return nil
}

type memVisMediaRepo struct {
	uow.VisitMediaRepository
	items map[uuid.UUID]*domain.VisitMedia
}

func (r *memVisMediaRepo) Add(_ context.Context, m *domain.VisitMedia) error {
	r.items[m.ID] = m
	return nil
}
func (r *memVisMediaRepo) Get(_ context.Context, visitID, mediaID uuid.UUID) (*domain.VisitMedia, error) {
	for _, m := range r.items {
		if m.VisitID == visitID && m.MediaID == mediaID {
			return m, nil
		}
	}
	return nil, nil
}
func (r *memVisMediaRepo) Exists(_ context.Context, visitID, mediaID uuid.UUID) (bool, error) {
	m, _ := r.Get(context.Background(), visitID, mediaID)
	return m != nil, nil
}
func (r *memVisMediaRepo) ListByVisit(_ context.Context, visitID uuid.UUID) ([]*domain.VisitMedia, error) {
	var out []*domain.VisitMedia
	for _, m := range r.items {
		if m.VisitID == visitID {
			out = append(out, m)
		}
	}
	return out, nil
}
func (r *memVisMediaRepo) Delete(_ context.Context, id uuid.UUID) error {
	delete(r.items, id)
	return nil
}

type memVisPlanRepo struct {
	uow.VisitPlanRepository
	items map[uuid.UUID]*domain.VisitPlan
}

func (r *memVisPlanRepo) Add(_ context.Context, p *domain.VisitPlan) error {
	r.items[p.ID] = p
	return nil
}
func (r *memVisPlanRepo) GetByEmployeeAndDate(_ context.Context, empID uuid.UUID, dt time.Time) (*domain.VisitPlan, error) {
	for _, p := range r.items {
		if p.EmployeeID == empID && p.PlanDate.Equal(dt) {
			return p, nil
		}
	}
	return nil, nil
}

type memVisPlanItemRepo struct {
	uow.VisitPlanItemRepository
	items []*domain.VisitPlanItem
}

func (r *memVisPlanItemRepo) AddMany(_ context.Context, list []*domain.VisitPlanItem) error {
	r.items = append(r.items, list...)
	return nil
}
func (r *memVisPlanItemRepo) DeleteByPlan(_ context.Context, _ uuid.UUID) error {
	r.items = nil
	return nil
}

type memVisRPRepo struct {
	uow.RetailPointRepository
	rp *domain.RetailPoint
}

func (r *memVisRPRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.RetailPoint, error) {
	if r.rp != nil && r.rp.ID == id {
		return r.rp, nil
	}
	return nil, nil
}
func (r *memVisRPRepo) ListByEmployeeAndWeekday(_ context.Context, _ uuid.UUID, _ domain.Weekday, _ bool) ([]*domain.RetailPoint, error) {
	return []*domain.RetailPoint{r.rp}, nil
}

type memVisEmpRepo struct {
	uow.EmployeeRepository
	emp *domain.Employee
}

func (r *memVisEmpRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.Employee, error) {
	if r.emp != nil && r.emp.ID == id {
		return r.emp, nil
	}
	return nil, nil
}

type memVisMediaObjRepo struct{ uow.MediaObjectRepository }

func (r *memVisMediaObjRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.MediaFile, error) {
	return &domain.MediaFile{ID: id}, nil
}
func (r *memVisMediaObjRepo) Exists(_ context.Context, _ uuid.UUID) (bool, error) {
	return true, nil
}

type fakeVisUOW struct {
	uow.UnitOfWork
	visits    *memVisRepo
	debts     *memVisDebtRepo
	media     *memVisMediaRepo
	plans     *memVisPlanRepo
	planItems *memVisPlanItemRepo
	rps       *memVisRPRepo
	emps      *memVisEmpRepo
	mediaObj  *memVisMediaObjRepo
}

func (f *fakeVisUOW) Visits() uow.VisitRepository          { return f.visits }
func (f *fakeVisUOW) VisitDebts() uow.VisitDebtRepository  { return f.debts }
func (f *fakeVisUOW) VisitMedia() uow.VisitMediaRepository { return f.media }
func (f *fakeVisUOW) VisitPlans() uow.VisitPlanRepository  { return f.plans }
func (f *fakeVisUOW) VisitPlanItems() uow.VisitPlanItemRepository {
	return f.planItems
}
func (f *fakeVisUOW) RetailPoints() uow.RetailPointRepository { return f.rps }
func (f *fakeVisUOW) Employees() uow.EmployeeRepository       { return f.emps }
func (f *fakeVisUOW) MediaObjects() uow.MediaObjectRepository {
	return f.mediaObj
}

type fakeVisMgr struct{ u *fakeVisUOW }

func (m *fakeVisMgr) Do(_ context.Context, fn func(uow.UnitOfWork) error) error { return fn(m.u) }

func TestVisitsDebtsMediaAndPlanGeneration(t *testing.T) {
	emp := domain.NewEmployee("+998901234567", "h", "Agent", domain.EmployeeRoleAgent)
	rp, _ := domain.NewRetailPoint("Shop", "Addr 1", domain.ClientTypeB)
	u := &fakeVisUOW{
		visits:    &memVisRepo{items: map[uuid.UUID]*domain.Visit{}},
		debts:     &memVisDebtRepo{items: map[uuid.UUID]*domain.VisitDebt{}},
		media:     &memVisMediaRepo{items: map[uuid.UUID]*domain.VisitMedia{}},
		plans:     &memVisPlanRepo{items: map[uuid.UUID]*domain.VisitPlan{}},
		planItems: &memVisPlanItemRepo{},
		rps:       &memVisRPRepo{rp: rp},
		emps:      &memVisEmpRepo{emp: emp},
		mediaObj:  &memVisMediaObjRepo{},
	}
	svc := NewService(&fakeVisMgr{u: u}, nil, nil, 1, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx := context.Background()

	v, err := svc.StartVisit(ctx, emp.ID, rp.ID)
	if err != nil || v.Status != domain.VisitStatusInProgress {
		t.Fatalf("start visit failed: %v", err)
	}

	debt, err := svc.AddVisitDebt(ctx, v.ID, decimal.NewFromInt(10000), nil)
	if err != nil {
		t.Fatalf("add debt failed: %v", err)
	}
	newAmt := decimal.NewFromInt(15000)
	if _, err := svc.UpdateVisitDebt(ctx, debt.ID, &newAmt, nil); err != nil {
		t.Fatalf("update debt failed: %v", err)
	}
	debts, _ := svc.ListVisitDebtsByRetailPoint(ctx, rp.ID)
	if len(debts) != 1 || !debts[0].Amount.Equal(newAmt) {
		t.Fatalf("unexpected debts: %+v", debts)
	}

	mediaID := uuid.New()
	if _, err := svc.AttachVisitMedia(ctx, v.ID, mediaID); err != nil {
		t.Fatalf("attach media failed: %v", err)
	}
	mlist, _ := svc.ListVisitMedia(ctx, v.ID)
	if len(mlist) != 1 {
		t.Fatalf("expected 1 visit media, got %d", len(mlist))
	}

	if _, err := svc.FinishVisit(ctx, v.ID); err != nil {
		t.Fatalf("finish visit failed: %v", err)
	}

	plan, err := svc.GenerateVisitPlanForEmployee(ctx, emp.ID, time.Now().UTC())
	if err != nil || len(plan.Items) != 1 {
		t.Fatalf("generate visit plan failed: %v", err)
	}
}
