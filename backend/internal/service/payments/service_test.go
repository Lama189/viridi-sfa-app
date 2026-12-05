package payments_test

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/Lama189/viridi-sfa-app/backend/internal/config"
	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	infraPayments "github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/payments"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/payments"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestCalculateVAT(t *testing.T) {
	// 11200 tiyin with 12% VAT included -> 11200 * 12 / 112 = 1200
	if got := infraPayments.CalculateVAT(11200, 12); got != 1200 {
		t.Fatalf("expected VAT 1200, got %d", got)
	}
	if got := infraPayments.CalculateVAT(10000, 0); got != 0 {
		t.Fatalf("expected VAT 0, got %d", got)
	}
}

func TestVerifyClickSignature(t *testing.T) {
	svc := payments.NewService(
		nil,
		config.PaymeConfig{},
		config.ClickConfig{SecretKey: "my_secret", ServiceID: "123"},
		config.FiscalConfig{},
		nil,
		nil,
	)

	req := payments.ClickFormRequest{
		ClickTransID:      "999",
		ServiceID:         "123",
		MerchantTransID:   "order-1",
		MerchantPrepareID: "prep-1",
		Amount:            "10000.00",
		Action:            "1",
		SignTime:          "2026-12-05 12:00:00",
	}
	raw := "999" + "123" + "my_secret" + "order-1" + "prep-1" + "10000.00" + "1" + "2026-12-05 12:00:00"
	sum := md5.Sum([]byte(raw))
	req.SignString = hex.EncodeToString(sum[:])

	if !svc.VerifyClickSignature(req, true) {
		t.Fatal("expected valid click signature")
	}
	req.Amount = "99999.00"
	if svc.VerifyClickSignature(req, true) {
		t.Fatal("expected tampered click signature to fail")
	}
}

type fakeOrderRepo struct {
	uow.OrderRepository
	order *domain.Order
}

func (f *fakeOrderRepo) GetByID(_ context.Context, _ uuid.UUID) (*domain.Order, error) {
	return f.order, nil
}

type fakeUoW struct {
	uow.UnitOfWork
	orders uow.OrderRepository
}

func (f *fakeUoW) Orders() uow.OrderRepository { return f.orders }

type fakeMgr struct {
	uow uow.UnitOfWork
}

func (m *fakeMgr) Do(_ context.Context, fn func(uow.UnitOfWork) error) error {
	return fn(m.uow)
}

func TestGenerateCheckoutLinkCashRejectedAndOnlineAllowed(t *testing.T) {
	order := domain.NewOrder(uuid.New(), uuid.New(), uuid.New(), nil)
	order.TotalAmount = decimal.NewFromInt(25000)
	order.PaymentMethod = domain.PaymentMethodCash

	mgr := &fakeMgr{uow: &fakeUoW{orders: &fakeOrderRepo{order: order}}}
	svc := payments.NewService(
		mgr,
		config.PaymeConfig{MerchantID: "m1", Key: "k1", CheckoutURL: "https://checkout.paycom.uz"},
		config.ClickConfig{ServiceID: "1", MerchantID: "2", SecretKey: "s", PayURL: "https://my.click.uz/services/pay"},
		config.FiscalConfig{},
		nil,
		nil,
	)

	if _, err := svc.GenerateCheckoutLink(context.Background(), payments.CheckoutRequestDTO{
		OrderID:  order.ID,
		Provider: domain.PaymentProviderPayme,
	}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for cash order checkout, got %v", err)
	}

	order.PaymentMethod = domain.PaymentMethodPayme
	res, err := svc.GenerateCheckoutLink(context.Background(), payments.CheckoutRequestDTO{
		OrderID:  order.ID,
		Provider: domain.PaymentProviderPayme,
		Locale:   "ru",
	})
	if err != nil {
		t.Fatalf("expected payme checkout link, got %v", err)
	}
	if res.CheckoutURL == "" {
		t.Fatal("expected non-empty checkout URL")
	}

	order.PaymentMethod = domain.PaymentMethodClick
	resClick, err := svc.GenerateCheckoutLink(context.Background(), payments.CheckoutRequestDTO{
		OrderID:  order.ID,
		Provider: domain.PaymentProviderClick,
	})
	if err != nil || resClick.CheckoutURL == "" {
		t.Fatalf("expected click checkout link, got err=%v", err)
	}
}
