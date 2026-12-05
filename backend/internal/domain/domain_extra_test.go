package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestUsersAndAuthEntities(t *testing.T) {
	emp := NewEmployee("+998901234567", "hash", "Agent One", EmployeeRoleAgent)
	if !emp.IsActive || emp.Role != EmployeeRoleAgent {
		t.Fatalf("unexpected employee: %+v", emp)
	}
	authEmp := AuthenticatedEmployeeFromEntity(emp)
	if authEmp.ID != emp.ID || authEmp.Role != emp.Role {
		t.Fatalf("unexpected auth employee: %+v", authEmp)
	}

	tgID := int64(123456789)
	cl := NewClient("+998901112233", "Client One", nil, &tgID)
	if !cl.IsActive || cl.TelegramChatID == nil || *cl.TelegramChatID != tgID {
		t.Fatalf("unexpected client: %+v", cl)
	}
	authCl := AuthenticatedClientFromEntity(cl)
	if authCl.ID != cl.ID || *authCl.TelegramChatID != tgID {
		t.Fatalf("unexpected auth client: %+v", authCl)
	}
}

func TestInventoryEntities(t *testing.T) {
	addr := "Tashkent"
	wh := NewWarehouse("Main", &addr)
	if !wh.IsActive || wh.Name != "Main" {
		t.Fatalf("unexpected warehouse: %+v", wh)
	}
	cat := NewCategory("Drinks")
	if !cat.IsActive || cat.Name != "Drinks" {
		t.Fatalf("unexpected category: %+v", cat)
	}

	sku := "SKU-01"
	prod := NewProduct(cat.ID, "Water", decimal.NewFromInt(5000), &sku, nil, decimal.NewFromFloat(0.5), decimal.NewFromFloat(1.0), 12)
	if prod.ItemsInBox != 12 || !prod.IsActive {
		t.Fatalf("unexpected product: %+v", prod)
	}
}

func TestStockWriteOffReturnAndAdjust(t *testing.T) {
	st, err := NewStock(uuid.New(), uuid.New(), 20, 5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := st.WriteOff(16); !errors.Is(err, ErrInsufficientStock) {
		t.Fatalf("expected ErrInsufficientStock, got %v", err)
	}
	if err := st.WriteOff(5); err != nil {
		t.Fatalf("unexpected write-off error: %v", err)
	}
	if st.Quantity != 15 || st.AvailableQuantity() != 10 {
		t.Fatalf("unexpected stock after write-off: %+v", st)
	}
	if err := st.ReturnProduct(3); err != nil {
		t.Fatalf("unexpected return error: %v", err)
	}
	if st.Quantity != 18 {
		t.Fatalf("expected quantity 18, got %d", st.Quantity)
	}
	if _, err := st.Adjust(4); err == nil {
		t.Fatal("expected error adjusting below reserved_quantity")
	}
	delta, err := st.Adjust(25)
	if err != nil || delta != 7 || st.Quantity != 25 {
		t.Fatalf("unexpected adjust result: delta=%d qty=%d err=%v", delta, st.Quantity, err)
	}
}

func TestOrderItemsAndPaymentHelpers(t *testing.T) {
	o := NewOrder(uuid.New(), uuid.New(), uuid.New(), nil)
	if _, err := NewOrderItem(o.ID, uuid.New(), 0, decimal.NewFromInt(100), decimal.Zero); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected validation error for 0 qty, got %v", err)
	}
	pID := uuid.New()
	it, err := NewOrderItem(o.ID, pID, 2, decimal.NewFromInt(1500), decimal.NewFromFloat(0.2))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := o.AddItem(it); err != nil {
		t.Fatalf("add item failed: %v", err)
	}
	if !o.TotalAmount.Equal(decimal.NewFromInt(3000)) {
		t.Fatalf("expected total 3000, got %s", o.TotalAmount)
	}

	prov := PaymentProviderPayme
	ref := "tx-1"
	o.MarkPaid(&prov, &ref, time.Now().UTC())
	if o.PaymentStatus != PaymentStatusPaid || o.PaymentProvider == nil || *o.PaymentProvider != PaymentProviderPayme {
		t.Fatalf("unexpected payment state: %+v", o)
	}
	o.MarkRefunded()
	if o.PaymentStatus != PaymentStatusRefunded {
		t.Fatalf("expected refunded, got %s", o.PaymentStatus)
	}

	if err := o.RemoveItem(pID); err != nil {
		t.Fatalf("remove item failed: %v", err)
	}
	if !o.TotalAmount.IsZero() {
		t.Fatalf("expected 0 total after remove, got %s", o.TotalAmount)
	}
}

func TestVisitDebtsPlansAndNotifications(t *testing.T) {
	vID := uuid.New()
	if _, err := NewVisitDebt(vID, decimal.NewFromInt(-1), nil); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected validation error for negative debt, got %v", err)
	}
	comment := "partial"
	debt, err := NewVisitDebt(vID, decimal.NewFromInt(50000), &comment)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !debt.Amount.Equal(decimal.NewFromInt(50000)) {
		t.Fatalf("unexpected debt amount: %s", debt.Amount)
	}

	plan := NewVisitPlan(uuid.New(), time.Now().UTC())
	if _, err := NewVisitPlanItem(plan.ID, uuid.New(), 0); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected validation error for 0 order, got %v", err)
	}
	item, err := NewVisitPlanItem(plan.ID, uuid.New(), 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if item.Order != 1 {
		t.Fatalf("expected order 1, got %d", item.Order)
	}
	if plan.Status != VisitPlanStatusPlanned {
		t.Fatalf("expected planned status, got %s", plan.Status)
	}

	notif := NewNotification(uuid.New(), "Order", "Created", "order", nil)
	if notif.IsRead {
		t.Fatal("expected unread notification")
	}
	notif.MarkAsRead()
	if !notif.IsRead || notif.ReadAt == nil {
		t.Fatal("expected notification marked as read")
	}

	dev := NewEmployeeDevice(uuid.New(), "fcm-1234567890", "android")
	if dev.FCMToken != "fcm-1234567890" {
		t.Fatalf("unexpected device: %+v", dev)
	}

	rp := NewRetailPointAssignment(uuid.New(), nil)
	if rp.EmployeeID != nil {
		t.Fatal("expected nil employee")
	}
	mem := NewRetailPointMember(uuid.New(), uuid.New())
	if mem.RetailPointID == uuid.Nil {
		t.Fatal("expected valid member")
	}
	rule := NewVisitScheduleRule(uuid.New(), WeekdayMonday)
	if !rule.IsActive || rule.Weekday != WeekdayMonday {
		t.Fatalf("unexpected rule: %+v", rule)
	}
}
