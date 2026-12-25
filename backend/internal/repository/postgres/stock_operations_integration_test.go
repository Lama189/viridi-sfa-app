//go:build integration

package postgres

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/catalog"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/shopspring/decimal"
)

// The app closes the stock dialog only if the response has available_quantity.
func TestIntegrationStockOperationResponses(t *testing.T) {
	_, mgr := setupIntegrationDB(t)
	ctx := context.Background()

	emp := domain.NewEmployee("+998901000050", "hash", "Admin", domain.EmployeeRoleAdmin)
	wh := domain.NewWarehouse("WH", nil)
	cat := domain.NewCategory("Water")
	sku := "SKU-S"
	prod := domain.NewProduct(cat.ID, "Water", decimal.NewFromInt(1000), &sku, nil, decimal.NewFromInt(1), decimal.NewFromInt(1), 1)
	stock, _ := domain.NewStock(wh.ID, prod.ID, 10, 4)
	err := mgr.Do(ctx, func(u uow.UnitOfWork) error {
		for _, step := range []func() error{
			func() error { return u.Employees().Add(ctx, emp) },
			func() error { return u.Warehouses().Add(ctx, wh) },
			func() error { return u.Categories().Add(ctx, cat) },
			func() error { return u.Products().Add(ctx, prod) },
			func() error { return u.Stocks().Add(ctx, stock) },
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

	svc := catalog.NewService(mgr, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	op := func(quantity int) catalog.StockOperationDTO {
		return catalog.StockOperationDTO{
			WarehouseID: wh.ID, ProductID: prod.ID, Quantity: quantity,
			ActorType: domain.ActorEmployee, ReferenceType: domain.StockRefReceipt, CreatedByID: &emp.ID,
		}
	}
	for _, tc := range []struct {
		name                string
		run                 func() (*catalog.StockOutputDTO, error)
		quantity, available float64
	}{
		{"replenish", func() (*catalog.StockOutputDTO, error) { return svc.IncreaseStock(ctx, op(5)) }, 15, 11},
		{"write-off", func() (*catalog.StockOutputDTO, error) { return svc.WriteOffStock(ctx, op(3)) }, 12, 8},
		{"adjust", func() (*catalog.StockOutputDTO, error) { return svc.AdjustStock(ctx, op(0), 4) }, 4, 0},
	} {
		res, err := tc.run()
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		raw, _ := json.Marshal(res)
		var got map[string]any
		_ = json.Unmarshal(raw, &got)
		if got["quantity"] != tc.quantity || got["reserved_quantity"] != 4.0 || got["available_quantity"] != tc.available {
			t.Fatalf("%s: unexpected response %s", tc.name, raw)
		}
	}

	txs, err := svc.ListStockTransactions(ctx, &wh.ID, nil, nil)
	if err != nil || len(txs) != 3 {
		t.Fatalf("expected 3 transactions, got %d (%v)", len(txs), err)
	}
}
