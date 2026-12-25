//go:build integration

package postgres

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/catalog"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/retail"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestIntegrationListFilters(t *testing.T) {
	_, mgr := setupIntegrationDB(t)
	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	open, closed := domain.NewWarehouse("Open", nil), domain.NewWarehouse("Closed", nil)
	closed.IsActive = false
	cat := domain.NewCategory("Water")
	sku := "SKU-F"
	prod := domain.NewProduct(cat.ID, "Water", decimal.NewFromInt(1000), &sku, nil, decimal.NewFromInt(1), decimal.NewFromInt(1), 1)
	refA, refB := uuid.New(), uuid.New()
	err := mgr.Do(ctx, func(u uow.UnitOfWork) error {
		for _, wh := range []*domain.Warehouse{open, closed} {
			if err := u.Warehouses().Add(ctx, wh); err != nil {
				return err
			}
		}
		if err := u.Categories().Add(ctx, cat); err != nil {
			return err
		}
		if err := u.Products().Add(ctx, prod); err != nil {
			return err
		}
		for _, ref := range []uuid.UUID{refA, refB} {
			tx := domain.NewStockTransaction(open.ID, prod.ID, 5, domain.StockTxReceipt, domain.StockRefReceipt, ref, domain.ActorSystem, nil)
			if err := u.StockTransactions().Add(ctx, tx); err != nil {
				return err
			}
		}
		// Equal names check that pages do not overlap.
		for _, address := range []string{"A", "B", "C"} {
			rp, err := domain.NewRetailPoint("Shop", address, domain.ClientTypeB)
			if err != nil {
				return err
			}
			if err := u.RetailPoints().Add(ctx, rp); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("insert data: %v", err)
	}

	catSvc := catalog.NewService(mgr, nil, logger)
	yes, no := true, false
	for _, tc := range []struct {
		name     string
		isActive *bool
		want     []string
	}{
		{"active", &yes, []string{"Open"}},
		{"inactive", &no, []string{"Closed"}},
		{"all", nil, []string{"Closed", "Open"}},
	} {
		list, err := catSvc.ListWarehouses(ctx, tc.isActive)
		if err != nil || len(list) != len(tc.want) {
			t.Fatalf("%s: got %d warehouses, err=%v", tc.name, len(list), err)
		}
		for i := range list {
			if list[i].Name != tc.want[i] {
				t.Fatalf("%s: got %s, want %s", tc.name, list[i].Name, tc.want[i])
			}
		}
	}

	txs, err := catSvc.ListStockTransactions(ctx, &open.ID, nil, &refA)
	if err != nil || len(txs) != 1 {
		t.Fatalf("reference filter: got %d transactions, err=%v", len(txs), err)
	}

	retSvc := retail.NewService(mgr, nil, logger)
	seen := map[uuid.UUID]bool{}
	for offset, want := range map[int]int{0: 2, 2: 1, 4: 0} {
		page, err := retSvc.ListRetailPointsPage(ctx, true, 2, offset)
		if err != nil || len(page) != want {
			t.Fatalf("offset %d: got %d points, err=%v", offset, len(page), err)
		}
		for _, rp := range page {
			seen[rp.ID] = true
		}
	}
	if len(seen) != 3 {
		t.Fatalf("pages overlap: %d unique points of 3", len(seen))
	}
}
