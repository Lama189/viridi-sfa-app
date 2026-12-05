package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestStockLifecycle(t *testing.T) {
	whID, prodID := uuid.New(), uuid.New()
	stock, err := domain.NewStock(whID, prodID, 10, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := stock.AvailableQuantity(); got != 10 {
		t.Fatalf("expected available=10, got %d", got)
	}

	if err := stock.Reserve(4); err != nil {
		t.Fatalf("reserve failed: %v", err)
	}
	if stock.AvailableQuantity() != 6 || stock.ReservedQuantity != 4 {
		t.Fatalf("unexpected stock state after reserve: %+v", stock)
	}

	if err := stock.Reserve(7); !errors.Is(err, domain.ErrInsufficientStock) {
		t.Fatalf("expected ErrInsufficientStock, got %v", err)
	}

	if err := stock.Sell(3); err != nil {
		t.Fatalf("sell failed: %v", err)
	}
	if stock.Quantity != 7 || stock.ReservedQuantity != 1 {
		t.Fatalf("unexpected stock state after sell: %+v", stock)
	}

	if err := stock.ReleaseReservation(1); err != nil {
		t.Fatalf("release failed: %v", err)
	}
	if stock.ReservedQuantity != 0 {
		t.Fatalf("expected reserved=0, got %d", stock.ReservedQuantity)
	}

	delta, err := stock.Adjust(12)
	if err != nil || delta != 5 || stock.Quantity != 12 {
		t.Fatalf("adjust failed: delta=%d qty=%d err=%v", delta, stock.Quantity, err)
	}
}

func TestOrderLifecycle(t *testing.T) {
	order := domain.NewOrder(uuid.New(), uuid.New(), uuid.New(), nil)
	if err := order.Confirm(nil); !errors.Is(err, domain.ErrInvalidOrderState) {
		t.Fatalf("expected ErrInvalidOrderState for empty order, got %v", err)
	}

	item, err := domain.NewOrderItem(order.ID, uuid.New(), 2, decimal.NewFromInt(100), decimal.NewFromFloat(1.5))
	if err != nil {
		t.Fatalf("new order item failed: %v", err)
	}
	if err := order.AddItem(item); err != nil {
		t.Fatalf("add item failed: %v", err)
	}
	if !order.TotalAmount.Equal(decimal.NewFromInt(200)) {
		t.Fatalf("expected totalAmount=200, got %s", order.TotalAmount)
	}

	if err := order.Confirm(nil); err != nil {
		t.Fatalf("confirm failed: %v", err)
	}
	if err := order.StartAssembly(); err != nil {
		t.Fatalf("start assembly failed: %v", err)
	}
	if err := order.CompleteAssembly(); err != nil {
		t.Fatalf("complete assembly failed: %v", err)
	}
	if err := order.Load(); err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if err := order.Ship(); err != nil {
		t.Fatalf("ship failed: %v", err)
	}
	visitID := uuid.New()
	if err := order.Deliver(&visitID); err != nil {
		t.Fatalf("deliver failed: %v", err)
	}
	if err := order.Cancel(); !errors.Is(err, domain.ErrInvalidOrderStatus) {
		t.Fatalf("expected ErrInvalidOrderStatus when cancelling delivered order, got %v", err)
	}
}

func TestVisitLifecycle(t *testing.T) {
	v := domain.NewVisit(uuid.New(), uuid.New())
	if v.IsActive() {
		t.Fatal("expected visit not active before start")
	}
	if err := v.Start(); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	if !v.IsActive() || !v.CanAddDebt() {
		t.Fatal("expected visit active after start")
	}
	if err := v.Finish(); err != nil {
		t.Fatalf("finish failed: %v", err)
	}
	if v.IsActive() {
		t.Fatal("expected visit not active after finish")
	}
	if err := v.Cancel(); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation when cancelling completed visit, got %v", err)
	}
}

func TestRetailPointValidation(t *testing.T) {
	if _, err := domain.NewRetailPoint("", "addr", domain.ClientTypeB); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected validation error for empty name, got %v", err)
	}
	rp, err := domain.NewRetailPoint("Shop", "Main st", domain.ClientTypeB)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	lat := decimal.NewFromInt(95)
	rp.Latitude = &lat
	if err := rp.Validate(); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected validation error for invalid latitude, got %v", err)
	}
}

func TestInviteCodeAndOutboxAndB2CError(t *testing.T) {
	now := time.Now().UTC()
	ttl := time.Hour
	code := domain.NewClientInviteCode(uuid.New(), "enc", "hash", uuid.New(), &ttl, now)
	if !code.IsAvailable(now) {
		t.Fatal("expected code available")
	}
	if err := code.Activate(uuid.New(), now.Add(2*time.Hour)); !errors.Is(err, domain.ErrInvalidInviteCode) {
		t.Fatalf("expected ErrInvalidInviteCode for expired code, got %v", err)
	}

	msg := domain.NewOutboxMessage(string(domain.OrderEventCreated), domain.AggregateOrder, uuid.New(), nil, now)
	if err := msg.MarkProcessed(now); err != nil {
		t.Fatalf("mark processed failed: %v", err)
	}
	if !msg.IsProcessed() {
		t.Fatal("expected outbox message processed")
	}

	b2cErr := &domain.B2CInsufficientStockError{Message: "not enough"}
	if !errors.Is(b2cErr, domain.ErrInsufficientStock) {
		t.Fatal("expected B2CInsufficientStockError to unwrap to ErrInsufficientStock")
	}
}
