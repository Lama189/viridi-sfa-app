package catalog

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestProductNameMustBeUnique(t *testing.T) {
	cat := domain.NewCategory("Drinks")
	u := &fakeCatUOW{
		cats:  &memCatRepo{items: map[uuid.UUID]*domain.Category{cat.ID: cat}},
		prods: &memProdRepo{items: map[uuid.UUID]*domain.Product{}},
	}
	svc := NewService(&fakeCatMgr{u: u}, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx := context.Background()
	create := func(name string) (*ProductOutputDTO, error) {
		return svc.CreateProduct(ctx, CreateProductDTO{CategoryID: cat.ID, Name: name, Price: decimal.NewFromInt(1), ItemsInBox: 1})
	}
	if _, err := create("Water"); err != nil {
		t.Fatal(err)
	}
	if _, err := create("Water"); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for a duplicate, got %v", err)
	}
	juice, err := create("Juice")
	if err != nil {
		t.Fatal(err)
	}
	taken, same := "Water", "Juice"
	if _, err := svc.UpdateProduct(ctx, juice.ID, UpdateProductDTO{Name: &taken}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation on rename, got %v", err)
	}
	if _, err := svc.UpdateProduct(ctx, juice.ID, UpdateProductDTO{Name: &same}); err != nil {
		t.Fatalf("saving the same name must work, got %v", err)
	}
}
