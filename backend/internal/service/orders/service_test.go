package orders

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/catalog"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type memOrdWhRepo struct {
	uow.WarehouseRepository
	wh *domain.Warehouse
}

func (r *memOrdWhRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.Warehouse, error) {
	if r.wh != nil && r.wh.ID == id {
		return r.wh, nil
	}
	return nil, nil
}

type memOrdRPRepo struct {
	uow.RetailPointRepository
	rp *domain.RetailPoint
}

func (r *memOrdRPRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.RetailPoint, error) {
	if r.rp != nil && r.rp.ID == id {
		return r.rp, nil
	}
	return nil, nil
}

type memOrdProdRepo struct {
	uow.ProductRepository
	byID  map[uuid.UUID]*domain.Product
	bySKU map[string]*domain.Product
}

func (r *memOrdProdRepo) ListByIDs(_ context.Context, ids []uuid.UUID) ([]*domain.Product, error) {
	var out []*domain.Product
	for _, id := range ids {
		if p := r.byID[id]; p != nil {
			out = append(out, p)
		}
	}
	return out, nil
}
func (r *memOrdProdRepo) ListBySKUs(_ context.Context, skus []string) ([]*domain.Product, error) {
	var out []*domain.Product
	for _, s := range skus {
		if p := r.bySKU[s]; p != nil {
			out = append(out, p)
		}
	}
	return out, nil
}

type ordStockKey struct{ wh, prod uuid.UUID }
type memOrdStockRepo struct {
	uow.StockRepository
	items map[ordStockKey]*domain.Stock
}

func (r *memOrdStockRepo) GetForUpdate(_ context.Context, wh, prod uuid.UUID) (*domain.Stock, error) {
	return r.items[ordStockKey{wh, prod}], nil
}
func (r *memOrdStockRepo) GetManyForUpdate(_ context.Context, wh uuid.UUID, prodIDs []uuid.UUID) ([]*domain.Stock, error) {
	var out []*domain.Stock
	for _, pid := range prodIDs {
		if st := r.items[ordStockKey{wh, pid}]; st != nil {
			out = append(out, st)
		}
	}
	return out, nil
}
func (r *memOrdStockRepo) ListByWarehouseAndProducts(_ context.Context, wh uuid.UUID, prodIDs []uuid.UUID) ([]*domain.Stock, error) {
	return r.GetManyForUpdate(context.Background(), wh, prodIDs)
}
func (r *memOrdStockRepo) Update(_ context.Context, st *domain.Stock) error {
	r.items[ordStockKey{st.WarehouseID, st.ProductID}] = st
	return nil
}

type memOrdTxRepo struct {
	uow.StockTransactionRepository
	items []*domain.StockTransaction
}

func (r *memOrdTxRepo) Add(_ context.Context, tx *domain.StockTransaction) error {
	r.items = append(r.items, tx)
	return nil
}
func (r *memOrdTxRepo) AcquireReferenceLock(_ context.Context, _ uuid.UUID) error { return nil }
func (r *memOrdTxRepo) ListByReference(_ context.Context, refID uuid.UUID) ([]*domain.StockTransaction, error) {
	var out []*domain.StockTransaction
	for _, tx := range r.items {
		if tx.ReferenceID == refID {
			out = append(out, tx)
		}
	}
	return out, nil
}

type memOrdRepo struct {
	uow.OrderRepository
	items map[uuid.UUID]*domain.Order
}

func (r *memOrdRepo) Add(_ context.Context, o *domain.Order) error { r.items[o.ID] = o; return nil }
func (r *memOrdRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.Order, error) {
	return r.items[id], nil
}
func (r *memOrdRepo) GetByIDHydrated(_ context.Context, id uuid.UUID) (*domain.Order, error) {
	return r.items[id], nil
}
func (r *memOrdRepo) Hydrate(_ context.Context, orders []*domain.Order) error {
	for _, o := range orders {
		o.RetailPoint = &domain.RetailPointShort{ID: o.RetailPointID}
	}
	return nil
}
func (r *memOrdRepo) ListByClient(_ context.Context, cid uuid.UUID, _ []domain.OrderStatus) ([]*domain.Order, error) {
	var out []*domain.Order
	for _, o := range r.items {
		if o.CreatedByID == cid {
			out = append(out, o)
		}
	}
	return out, nil
}
func (r *memOrdRepo) ListByRetailPoint(_ context.Context, rpID uuid.UUID, _ []domain.OrderStatus) ([]*domain.Order, error) {
	var out []*domain.Order
	for _, o := range r.items {
		if o.RetailPointID == rpID {
			out = append(out, o)
		}
	}
	return out, nil
}
func (r *memOrdRepo) ListByRetailPoints(_ context.Context, rpIDs []uuid.UUID, _ []domain.OrderStatus) ([]*domain.Order, error) {
	set := map[uuid.UUID]bool{}
	for _, id := range rpIDs {
		set[id] = true
	}
	var out []*domain.Order
	for _, o := range r.items {
		if set[o.RetailPointID] {
			out = append(out, o)
		}
	}
	return out, nil
}
func (r *memOrdRepo) ListByPlannedVisit(_ context.Context, planID uuid.UUID, statuses []domain.OrderStatus) ([]*domain.Order, error) {
	var out []*domain.Order
	for _, o := range r.items {
		if o.PlannedVisitID != nil && *o.PlannedVisitID == planID {
			if len(statuses) == 0 || o.Status == statuses[0] {
				out = append(out, o)
			}
		}
	}
	return out, nil
}
func (r *memOrdRepo) Update(_ context.Context, o *domain.Order) error { r.items[o.ID] = o; return nil }
func (r *memOrdRepo) GetCountsByStatus(_ context.Context, _ *uuid.UUID) (map[domain.OrderStatus]int, error) {
	res := map[domain.OrderStatus]int{}
	for _, o := range r.items {
		res[o.Status]++
	}
	return res, nil
}

type memOrdOutboxRepo struct {
	uow.OutboxRepository
	msgs []*domain.OutboxMessage
}

func (r *memOrdOutboxRepo) Add(_ context.Context, m *domain.OutboxMessage) error {
	r.msgs = append(r.msgs, m)
	return nil
}

type memOrdMemberRepo struct {
	uow.RetailPointMemberRepository
	allowed bool
}

func (r *memOrdMemberRepo) Exists(_ context.Context, _, _ uuid.UUID) (bool, error) {
	return r.allowed, nil
}

type memOrdPlanRepo struct {
	uow.VisitPlanRepository
	plan *domain.VisitPlan
}

func (r *memOrdPlanRepo) GetByEmployeeAndDate(_ context.Context, _ uuid.UUID, _ time.Time) (*domain.VisitPlan, error) {
	return r.plan, nil
}

func (r *memOrdPlanRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.VisitPlan, error) {
	if r.plan != nil && r.plan.ID == id {
		return r.plan, nil
	}
	return nil, nil
}
func (r *memOrdPlanRepo) FindNextPlanForRetailPoint(_ context.Context, empID, _ uuid.UUID, from time.Time) (*domain.VisitPlan, error) {
	if r.plan != nil && r.plan.EmployeeID == empID && !r.plan.PlanDate.Before(from) {
		return r.plan, nil
	}
	return nil, nil
}

type memOrdAssignRepo struct {
	uow.RetailPointAssignmentRepository
	assignment *domain.RetailPointAssignment
}

func (r *memOrdAssignRepo) GetByRetailPointID(_ context.Context, _ uuid.UUID) (*domain.RetailPointAssignment, error) {
	return r.assignment, nil
}

type memOrdVisitRepo struct {
	uow.VisitRepository
	visit *domain.Visit
}

func (r *memOrdVisitRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.Visit, error) {
	if r.visit != nil && r.visit.ID == id {
		return r.visit, nil
	}
	return nil, nil
}
func (r *memOrdVisitRepo) ListByEmployee(_ context.Context, empID uuid.UUID, _ bool, _ int) ([]*domain.Visit, error) {
	if r.visit != nil && r.visit.EmployeeID == empID && r.visit.IsActive() {
		return []*domain.Visit{r.visit}, nil
	}
	return nil, nil
}

type memOrdItemRepo struct{ uow.OrderItemRepository }

func (r *memOrdItemRepo) Add(_ context.Context, _ *domain.OrderItem) error { return nil }

type memOrdClientRepo struct {
	uow.ClientRepository
	byID map[uuid.UUID]*domain.Client
}

func (r *memOrdClientRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.Client, error) {
	return r.byID[id], nil
}

type memOrdEmployeeRepo struct {
	uow.EmployeeRepository
	byID map[uuid.UUID]*domain.Employee
}

func (r *memOrdEmployeeRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.Employee, error) {
	return r.byID[id], nil
}

func (f *fakeOrdUOW) addEmployee() uuid.UUID {
	e := domain.NewEmployee("+998900000001", "hash", "Agent", domain.EmployeeRoleAgent)
	f.employees.byID[e.ID] = e
	return e.ID
}

type fakeOrdUOW struct {
	uow.UnitOfWork
	wh         *memOrdWhRepo
	rp         *memOrdRPRepo
	prods      *memOrdProdRepo
	stocks     *memOrdStockRepo
	txs        *memOrdTxRepo
	orders     *memOrdRepo
	orderItems *memOrdItemRepo
	outbox     *memOrdOutboxRepo
	members    *memOrdMemberRepo
	plans      *memOrdPlanRepo
	assigns    *memOrdAssignRepo
	visits     *memOrdVisitRepo
	clients    *memOrdClientRepo
	employees  *memOrdEmployeeRepo
}

func (f *fakeOrdUOW) Warehouses() uow.WarehouseRepository               { return f.wh }
func (f *fakeOrdUOW) RetailPoints() uow.RetailPointRepository           { return f.rp }
func (f *fakeOrdUOW) Products() uow.ProductRepository                   { return f.prods }
func (f *fakeOrdUOW) Stocks() uow.StockRepository                       { return f.stocks }
func (f *fakeOrdUOW) StockTransactions() uow.StockTransactionRepository { return f.txs }
func (f *fakeOrdUOW) Orders() uow.OrderRepository                       { return f.orders }
func (f *fakeOrdUOW) OrderItems() uow.OrderItemRepository               { return f.orderItems }
func (f *fakeOrdUOW) Outbox() uow.OutboxRepository                      { return f.outbox }
func (f *fakeOrdUOW) RetailPointMembers() uow.RetailPointMemberRepository {
	return f.members
}
func (f *fakeOrdUOW) RetailPointAssignments() uow.RetailPointAssignmentRepository {
	return f.assigns
}
func (f *fakeOrdUOW) Visits() uow.VisitRepository         { return f.visits }
func (f *fakeOrdUOW) VisitPlans() uow.VisitPlanRepository { return f.plans }
func (f *fakeOrdUOW) Clients() uow.ClientRepository       { return f.clients }
func (f *fakeOrdUOW) Employees() uow.EmployeeRepository   { return f.employees }

type fakeOrdMgr struct{ u *fakeOrdUOW }

func (m *fakeOrdMgr) Do(_ context.Context, fn func(uow.UnitOfWork) error) error { return fn(m.u) }

func setupOrdersTest() (*Service, *fakeOrdUOW, *domain.Warehouse, *domain.RetailPoint, *domain.Product) {
	wh := domain.NewWarehouse("Main", nil)
	rp, _ := domain.NewRetailPoint("Shop", "Addr", domain.ClientTypeB)
	catID := uuid.New()
	sku := "SKU-001"
	prod := domain.NewProduct(catID, "Water", decimal.NewFromInt(10000), &sku, nil, decimal.NewFromFloat(0.5), decimal.NewFromFloat(1.0), 1)
	st, _ := domain.NewStock(wh.ID, prod.ID, 20, 0)

	u := &fakeOrdUOW{
		wh:         &memOrdWhRepo{wh: wh},
		rp:         &memOrdRPRepo{rp: rp},
		prods:      &memOrdProdRepo{byID: map[uuid.UUID]*domain.Product{prod.ID: prod}, bySKU: map[string]*domain.Product{sku: prod}},
		stocks:     &memOrdStockRepo{items: map[ordStockKey]*domain.Stock{{wh.ID, prod.ID}: st}},
		txs:        &memOrdTxRepo{},
		orders:     &memOrdRepo{items: map[uuid.UUID]*domain.Order{}},
		orderItems: &memOrdItemRepo{},
		outbox:     &memOrdOutboxRepo{},
		members:    &memOrdMemberRepo{allowed: true},
		plans:      &memOrdPlanRepo{},
		assigns:    &memOrdAssignRepo{},
		visits:     &memOrdVisitRepo{},
		clients:    &memOrdClientRepo{byID: map[uuid.UUID]*domain.Client{}},
		employees:  &memOrdEmployeeRepo{byID: map[uuid.UUID]*domain.Employee{}},
	}
	mgr := &fakeOrdMgr{u: u}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	catSvc := catalog.NewService(mgr, nil, logger)
	svc := NewService(mgr, catSvc, 1, logger)
	return svc, u, wh, rp, prod
}

func TestOrdersCreateTransitionAndB2CFlow(t *testing.T) {
	svc, u, wh, rp, prod := setupOrdersTest()
	ctx := context.Background()
	empID := u.addEmployee()

	ord, err := svc.CreateOrder(ctx, CreateOrderDTO{
		WarehouseID:   wh.ID,
		CreatedByID:   empID,
		RetailPointID: rp.ID,
		Items:         []OrderItemInput{{ProductID: prod.ID, Quantity: 5}},
	}, domain.ActorEmployee)
	if err != nil || ord.Status != domain.OrderStatusPending {
		t.Fatalf("create order failed: %v", err)
	}
	st := u.stocks.items[ordStockKey{wh.ID, prod.ID}]
	if st.ReservedQuantity != 5 || st.AvailableQuantity() != 15 {
		t.Fatalf("expected reserved=5 available=15, got %+v", st)
	}

	if _, err := svc.TransitionOrderStatus(ctx, ord.ID, empID, "confirm", nil); err != nil {
		t.Fatalf("confirm failed: %v", err)
	}
	if _, err := svc.TransitionOrderStatus(ctx, ord.ID, empID, "cancel", nil); err != nil {
		t.Fatalf("cancel failed: %v", err)
	}
	if st.ReservedQuantity != 0 || st.AvailableQuantity() != 20 {
		t.Fatalf("expected reservation released on cancel, got %+v", st)
	}

	// B2C check + idempotent reserve + commit
	chk, err := svc.B2CCheckStocks(ctx, wh.ID, []string{"SKU-001"})
	if err != nil || len(chk.Items) != 1 || chk.Items[0].AvailableQuantity != 20 {
		t.Fatalf("unexpected b2c check: %+v err=%v", chk, err)
	}

	refID := uuid.New()
	if _, err := svc.B2CReserveStocks(ctx, wh.ID, refID, []B2CSKUItem{{SKU: "SKU-001", Quantity: 4}}); err != nil {
		t.Fatalf("b2c reserve failed: %v", err)
	}
	// Idempotent second call
	res2, err := svc.B2CReserveStocks(ctx, wh.ID, refID, []B2CSKUItem{{SKU: "SKU-001", Quantity: 4}})
	if err != nil || res2.Status != "success" {
		t.Fatalf("b2c idempotent reserve failed: %v", err)
	}
	if st.ReservedQuantity != 4 {
		t.Fatalf("expected reserved=4 (not 8), got %d", st.ReservedQuantity)
	}

	// Insufficient stock
	var b2cErr *domain.B2CInsufficientStockError
	if _, err := svc.B2CReserveStocks(ctx, wh.ID, uuid.New(), []B2CSKUItem{{SKU: "SKU-001", Quantity: 99}}); !errors.As(err, &b2cErr) {
		t.Fatalf("expected B2CInsufficientStockError, got %v", err)
	}

	if _, err := svc.B2CCommitStocks(ctx, wh.ID, refID, []B2CSKUItem{{SKU: "SKU-001", Quantity: 4}}); err != nil {
		t.Fatalf("b2c commit failed: %v", err)
	}
	if st.Quantity != 16 || st.ReservedQuantity != 0 {
		t.Fatalf("expected qty=16 reserved=0 after commit, got %+v", st)
	}
}
