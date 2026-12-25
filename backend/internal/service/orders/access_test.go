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
