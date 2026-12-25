package orders

import (
	"context"
	"errors"
	"testing"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
)

func TestValidateOrderAccess(t *testing.T) {
	_, u, _, rp, _ := setupOrdersTest()
	ctx := context.Background()
	empID := uuid.New()
	visitID := uuid.New()
	dto := CreateOrderDTO{RetailPointID: rp.ID, CreatedByID: empID}

	if err := validateOrderAccess(ctx, u, dto, domain.ActorClient); err != nil {
		t.Fatalf("member must be allowed, got %v", err)
	}
	u.members.allowed = false
	if err := validateOrderAccess(ctx, u, dto, domain.ActorClient); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for a foreign point, got %v", err)
	}
	u.members.allowed = true
	dto.SourceVisitID = &visitID
	if err := validateOrderAccess(ctx, u, dto, domain.ActorClient); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for a client visit, got %v", err)
	}
	if err := validateOrderAccess(ctx, u, dto, domain.ActorEmployee); !errors.Is(err, domain.ErrVisitNotFound) {
		t.Fatalf("expected ErrVisitNotFound, got %v", err)
	}
}

func TestB2CFinalizeStaysWithinReservation(t *testing.T) {
	svc, u, wh, _, prod := setupOrdersTest()
	ctx := context.Background()
	first, second := uuid.New(), uuid.New()
	for _, ref := range []uuid.UUID{first, second} {
		if _, err := svc.B2CReserveStocks(ctx, wh.ID, ref, []B2CSKUItem{{SKU: "SKU-001", Quantity: 4}}); err != nil {
			t.Fatal(err)
		}
	}
	tooMany := []B2CSKUItem{{SKU: "SKU-001", Quantity: 3}, {SKU: "SKU-001", Quantity: 3}}
	if _, err := svc.B2CReleaseStocks(ctx, wh.ID, first, tooMany); !errors.Is(err, domain.ErrInvalidOrderState) {
		t.Fatalf("expected release to be rejected, got %v", err)
	}
	if _, err := svc.B2CCommitStocks(ctx, wh.ID, first, tooMany); !errors.Is(err, domain.ErrInvalidOrderState) {
		t.Fatalf("expected commit to be rejected, got %v", err)
	}
	if got := u.stocks.items[ordStockKey{wh.ID, prod.ID}].ReservedQuantity; got != 8 {
		t.Fatalf("reservation must stay 8, got %d", got)
	}
}
