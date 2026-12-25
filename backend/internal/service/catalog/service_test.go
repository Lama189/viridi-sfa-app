package catalog

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type memCatRepo struct {
	uow.CategoryRepository
	items map[uuid.UUID]*domain.Category
}

func (r *memCatRepo) Add(_ context.Context, c *domain.Category) error { r.items[c.ID] = c; return nil }
func (r *memCatRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.Category, error) {
	return r.items[id], nil
}
func (r *memCatRepo) ExistsByName(_ context.Context, name string) (bool, error) {
	for _, c := range r.items {
		if c.Name == name {
			return true, nil
		}
	}
	return false, nil
}
func (r *memCatRepo) ListAll(_ context.Context, _ bool) ([]*domain.Category, error) {
	var out []*domain.Category
	for _, c := range r.items {
		out = append(out, c)
	}
	return out, nil
}
func (r *memCatRepo) Update(_ context.Context, c *domain.Category) error {
	r.items[c.ID] = c
	return nil
}
func (r *memCatRepo) Delete(_ context.Context, id uuid.UUID) error {
	delete(r.items, id)
	return nil
}

type memWhRepo struct {
	uow.WarehouseRepository
	items map[uuid.UUID]*domain.Warehouse
}

func (r *memWhRepo) Add(_ context.Context, w *domain.Warehouse) error { r.items[w.ID] = w; return nil }
func (r *memWhRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.Warehouse, error) {
	return r.items[id], nil
}
func (r *memWhRepo) ExistsByName(_ context.Context, name string) (bool, error) {
	for _, w := range r.items {
		if w.Name == name {
			return true, nil
		}
	}
	return false, nil
}
func (r *memWhRepo) ListAll(_ context.Context, _ bool) ([]*domain.Warehouse, error) {
	var out []*domain.Warehouse
	for _, w := range r.items {
		out = append(out, w)
	}
	return out, nil
}
func (r *memWhRepo) Update(_ context.Context, w *domain.Warehouse) error {
	r.items[w.ID] = w
	return nil
}

type memProdRepo struct {
	uow.ProductRepository
	items map[uuid.UUID]*domain.Product
}

func (r *memProdRepo) Add(_ context.Context, p *domain.Product) error { r.items[p.ID] = p; return nil }
func (r *memProdRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.Product, error) {
	return r.items[id], nil
}
func (r *memProdRepo) GetBySKU(_ context.Context, sku string) (*domain.Product, error) {
	for _, p := range r.items {
		if p.SKU != nil && *p.SKU == sku {
			return p, nil
		}
	}
	return nil, nil
}
func (r *memProdRepo) ExistsByName(_ context.Context, name string) (bool, error) {
	for _, p := range r.items {
		if p.Name == name {
			return true, nil
		}
	}
	return false, nil
}
func (r *memProdRepo) ExistsBySKU(_ context.Context, sku string) (bool, error) {
	for _, p := range r.items {
		if p.SKU != nil && *p.SKU == sku {
			return true, nil
		}
	}
	return false, nil
}
func (r *memProdRepo) ListAll(_ context.Context, _ bool) ([]*domain.Product, error) {
	var out []*domain.Product
	for _, p := range r.items {
		out = append(out, p)
	}
	return out, nil
}
func (r *memProdRepo) Update(_ context.Context, p *domain.Product) error {
	r.items[p.ID] = p
	return nil
}
func (r *memProdRepo) Delete(_ context.Context, id uuid.UUID) error {
	delete(r.items, id)
	return nil
}

type stockKey struct{ wh, prod uuid.UUID }
type memStockRepo struct {
	uow.StockRepository
	items map[stockKey]*domain.Stock
}

func (r *memStockRepo) Add(_ context.Context, s *domain.Stock) error {
	r.items[stockKey{s.WarehouseID, s.ProductID}] = s
	return nil
}
func (r *memStockRepo) Get(_ context.Context, wh, prod uuid.UUID) (*domain.Stock, error) {
	return r.items[stockKey{wh, prod}], nil
}
func (r *memStockRepo) Exists(_ context.Context, wh, prod uuid.UUID) (bool, error) {
	return r.items[stockKey{wh, prod}] != nil, nil
}
func (r *memStockRepo) GetForUpdate(ctx context.Context, wh, prod uuid.UUID) (*domain.Stock, error) {
	return r.Get(ctx, wh, prod)
}
func (r *memStockRepo) Update(_ context.Context, s *domain.Stock) error {
	r.items[stockKey{s.WarehouseID, s.ProductID}] = s
	return nil
}

type memTxRepo struct {
	uow.StockTransactionRepository
	items []*domain.StockTransaction
}

func (r *memTxRepo) Add(_ context.Context, tx *domain.StockTransaction) error {
	r.items = append(r.items, tx)
	return nil
}
func (r *memTxRepo) List(_ context.Context, _ *uuid.UUID, _ *uuid.UUID, _ *uuid.UUID) ([]*domain.StockTransaction, error) {
	return r.items, nil
}
func (r *memTxRepo) ListByProduct(_ context.Context, prodID uuid.UUID) ([]*domain.StockTransaction, error) {
	var out []*domain.StockTransaction
	for _, tx := range r.items {
		if tx.ProductID == prodID {
			out = append(out, tx)
		}
	}
	return out, nil
}
func (r *memTxRepo) ListByWarehouse(_ context.Context, whID uuid.UUID) ([]*domain.StockTransaction, error) {
	var out []*domain.StockTransaction
	for _, tx := range r.items {
		if tx.WarehouseID == whID {
			out = append(out, tx)
		}
	}
	return out, nil
}

type fakeCatUOW struct {
	uow.UnitOfWork
	cats   *memCatRepo
	whs    *memWhRepo
	prods  *memProdRepo
	stocks *memStockRepo
	txs    *memTxRepo
}

func (f *fakeCatUOW) Categories() uow.CategoryRepository                { return f.cats }
func (f *fakeCatUOW) Warehouses() uow.WarehouseRepository               { return f.whs }
func (f *fakeCatUOW) Products() uow.ProductRepository                   { return f.prods }
func (f *fakeCatUOW) Stocks() uow.StockRepository                       { return f.stocks }
func (f *fakeCatUOW) StockTransactions() uow.StockTransactionRepository { return f.txs }

type fakeCatMgr struct{ u *fakeCatUOW }

func (m *fakeCatMgr) Do(_ context.Context, fn func(uow.UnitOfWork) error) error { return fn(m.u) }

func TestCatalogAndStockServiceLifecycle(t *testing.T) {
	u := &fakeCatUOW{
		cats:   &memCatRepo{items: map[uuid.UUID]*domain.Category{}},
		whs:    &memWhRepo{items: map[uuid.UUID]*domain.Warehouse{}},
		prods:  &memProdRepo{items: map[uuid.UUID]*domain.Product{}},
		stocks: &memStockRepo{items: map[stockKey]*domain.Stock{}},
		txs:    &memTxRepo{},
	}
	svc := NewService(&fakeCatMgr{u: u}, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx := context.Background()

	cat, err := svc.CreateCategory(ctx, "Drinks")
	if err != nil {
		t.Fatalf("create category failed: %v", err)
	}
	if _, err := svc.CreateCategory(ctx, "Drinks"); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for duplicate category, got %v", err)
	}

	wh, err := svc.CreateWarehouse(ctx, "Central", nil)
	if err != nil {
		t.Fatalf("create warehouse failed: %v", err)
	}

	sku := "SKU-100"
	prod, err := svc.CreateProduct(ctx, CreateProductDTO{
		CategoryID: cat.ID,
		Name:       "Cola",
		SKU:        &sku,
		Price:      decimal.NewFromInt(12000),
		ItemsInBox: 6,
	})
	if err != nil {
		t.Fatalf("create product failed: %v", err)
	}
	if _, err := svc.CreateProduct(ctx, CreateProductDTO{
		CategoryID: cat.ID, Name: "Cola 2", SKU: &sku, Price: decimal.NewFromInt(12000), ItemsInBox: 6,
	}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for duplicate SKU, got %v", err)
	}

	if _, err := svc.CreateStock(ctx, wh.ID, prod.ID); err != nil {
		t.Fatalf("create stock failed: %v", err)
	}
	if _, err := svc.CreateStock(ctx, wh.ID, prod.ID); !errors.Is(err, domain.ErrStockAlreadyExists) {
		t.Fatalf("expected ErrStockAlreadyExists, got %v", err)
	}

	st, err := svc.IncreaseStock(ctx, StockOperationDTO{
		WarehouseID: wh.ID, ProductID: prod.ID, Quantity: 50, ActorType: domain.ActorEmployee, ReferenceType: domain.StockRefReceipt,
	})
	if err != nil || st.Quantity != 50 {
		t.Fatalf("increase stock failed: %v", err)
	}

	st, err = svc.WriteOffStock(ctx, StockOperationDTO{
		WarehouseID: wh.ID, ProductID: prod.ID, Quantity: 10, ActorType: domain.ActorEmployee, ReferenceType: domain.StockRefWriteOff,
	})
	if err != nil || st.Quantity != 40 {
		t.Fatalf("write-off failed: %v", err)
	}

	if _, err := svc.WriteOffStock(ctx, StockOperationDTO{
		WarehouseID: wh.ID, ProductID: prod.ID, Quantity: 100, ActorType: domain.ActorEmployee, ReferenceType: domain.StockRefWriteOff,
	}); !errors.Is(err, domain.ErrInsufficientStock) {
		t.Fatalf("expected ErrInsufficientStock, got %v", err)
	}

	st, err = svc.AdjustStock(ctx, StockOperationDTO{
		WarehouseID: wh.ID, ProductID: prod.ID, ActorType: domain.ActorEmployee, ReferenceType: domain.StockRefInventory,
	}, 35)
	if err != nil || st.Quantity != 35 {
		t.Fatalf("adjust failed: %v", err)
	}

	txs, err := svc.ListStockTransactions(ctx, &wh.ID, &prod.ID, nil)
	if err != nil || len(txs) != 3 {
		t.Fatalf("expected 3 stock transactions, got %d err=%v", len(txs), err)
	}
}
