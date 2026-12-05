package payments

import (
	"context"
	"crypto/md5"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/config"
	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type memPayRepo struct {
	uow.PaymentRepository
	byID         map[uuid.UUID]*domain.PaymentTransaction
	byProviderTx map[string]*domain.PaymentTransaction
}

func (r *memPayRepo) Add(_ context.Context, p *domain.PaymentTransaction) error {
	r.byID[p.ID] = p
	r.byProviderTx[p.ExternalID] = p
	return nil
}
func (r *memPayRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.PaymentTransaction, error) {
	return r.byID[id], nil
}
func (r *memPayRepo) GetPaymeKey(_ context.Context) (*domain.PaymeKey, error) {
	return nil, nil
}
func (r *memPayRepo) GetByProviderExternalID(_ context.Context, _ domain.PaymentProvider, extID string) (*domain.PaymentTransaction, error) {
	return r.byProviderTx[extID], nil
}
func (r *memPayRepo) GetByProviderExternalIDForUpdate(ctx context.Context, p domain.PaymentProvider, extID string) (*domain.PaymentTransaction, error) {
	return r.GetByProviderExternalID(ctx, p, extID)
}
func (r *memPayRepo) HasActiveTransaction(_ context.Context, _ uuid.UUID, _ domain.PaymentProvider, _ int64) (bool, error) {
	return false, nil
}
func (r *memPayRepo) ListPaymeByPeriod(_ context.Context, _, _ int64) ([]*domain.PaymentTransaction, error) {
	return nil, nil
}
func (r *memPayRepo) UpdateFiscalData(_ context.Context, _ uuid.UUID, _ map[string]any) error {
	return nil
}
func (r *memPayRepo) UpsertPaymeKey(_ context.Context, _ *domain.PaymeKey) error {
	return nil
}
func (r *memPayRepo) GetByOrderAndProvider(_ context.Context, ordID uuid.UUID, prov domain.PaymentProvider) (*domain.PaymentTransaction, error) {
	for _, p := range r.byID {
		if p.OrderID == ordID && p.Provider == prov {
			return p, nil
		}
	}
	return nil, nil
}
func (r *memPayRepo) Update(_ context.Context, p *domain.PaymentTransaction) error {
	return r.Add(context.Background(), p)
}
func (r *memPayRepo) ListByTimeRange(_ context.Context, _ domain.PaymentProvider, _, _ time.Time) ([]*domain.PaymentTransaction, error) {
	var out []*domain.PaymentTransaction
	for _, p := range r.byID {
		out = append(out, p)
	}
	return out, nil
}

type memPayOrdRepo struct {
	uow.OrderRepository
	items map[uuid.UUID]*domain.Order
}

func (r *memPayOrdRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.Order, error) {
	return r.items[id], nil
}
func (r *memPayOrdRepo) GetByIDHydrated(_ context.Context, id uuid.UUID) (*domain.Order, error) {
	return r.items[id], nil
}
func (r *memPayOrdRepo) GetByIDForUpdate(_ context.Context, id uuid.UUID) (*domain.Order, error) {
	return r.items[id], nil
}
func (r *memPayOrdRepo) Update(_ context.Context, o *domain.Order) error {
	r.items[o.ID] = o
	return nil
}

type memPayOutboxRepo struct{ uow.OutboxRepository }

func (r *memPayOutboxRepo) Add(_ context.Context, _ *domain.OutboxMessage) error { return nil }

type memPayProdRepo struct{ uow.ProductRepository }

func (r *memPayProdRepo) ListByIDs(_ context.Context, _ []uuid.UUID) ([]*domain.Product, error) {
	return nil, nil
}

type memPayMemberRepo struct {
	uow.RetailPointMemberRepository
	allowed bool
}

func (r *memPayMemberRepo) Exists(_ context.Context, _, _ uuid.UUID) (bool, error) {
	return r.allowed, nil
}

type payUOW struct {
	uow.UnitOfWork
	pays    *memPayRepo
	orders  *memPayOrdRepo
	prods   *memPayProdRepo
	outbox  *memPayOutboxRepo
	members *memPayMemberRepo
}

func (u *payUOW) Payments() uow.PaymentRepository                     { return u.pays }
func (u *payUOW) Orders() uow.OrderRepository                         { return u.orders }
func (u *payUOW) Products() uow.ProductRepository                     { return u.prods }
func (u *payUOW) Outbox() uow.OutboxRepository                        { return u.outbox }
func (u *payUOW) RetailPointMembers() uow.RetailPointMemberRepository { return u.members }

type payMgr struct{ u *payUOW }

func (m *payMgr) Do(_ context.Context, fn func(uow.UnitOfWork) error) error { return fn(m.u) }

func newTestPaymentsService() (*Service, *payUOW, *domain.Order) {
	ord := domain.NewOrder(uuid.New(), uuid.New(), uuid.New(), nil)
	ord.TotalAmount = decimal.NewFromInt(50000)
	ord.PaymentMethod = domain.PaymentMethodPayme

	u := &payUOW{
		pays: &memPayRepo{
			byID:         map[uuid.UUID]*domain.PaymentTransaction{},
			byProviderTx: map[string]*domain.PaymentTransaction{},
		},
		orders:  &memPayOrdRepo{items: map[uuid.UUID]*domain.Order{ord.ID: ord}},
		members: &memPayMemberRepo{},
		prods:   &memPayProdRepo{},
		outbox:  &memPayOutboxRepo{},
	}
	svc := NewService(
		&payMgr{u: u},
		config.PaymeConfig{MerchantID: "m1", Key: "payme-secret", AccountField: "order_id"},
		config.ClickConfig{MerchantID: "cm1", ServiceID: "cs1", SecretKey: "click-secret"},
		config.FiscalConfig{},
		nil,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
	return svc, u, ord
}

func TestPaymeRPCLifecycleAndErrors(t *testing.T) {
	svc, _, ord := newTestPaymentsService()
	ctx := context.Background()

	// Auth verification
	validAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("Paycom:payme-secret"))
	if !svc.VerifyPaymeAuth(ctx, validAuth) {
		t.Fatal("expected valid Payme Basic auth")
	}
	if svc.VerifyPaymeAuth(ctx, "Basic invalid") {
		t.Fatal("expected invalid Payme auth rejected")
	}

	params := map[string]any{
		"amount":  float64(5000000),
		"account": map[string]any{"order_id": ord.ID.String()},
	}

	// CheckPerformTransaction -> allow
	resp := svc.HandlePaymeRPC(ctx, PaymeRPCRequest{ID: 1, Method: "CheckPerformTransaction", Params: params})
	if resp.Error != nil {
		t.Fatalf("unexpected error on CheckPerformTransaction: %+v", resp.Error)
	}

	// CreateTransaction
	createParams := map[string]any{
		"id":      "payme-tx-1",
		"time":    float64(time.Now().UnixMilli()),
		"amount":  float64(5000000),
		"account": map[string]any{"order_id": ord.ID.String()},
	}
	resp = svc.HandlePaymeRPC(ctx, PaymeRPCRequest{ID: 2, Method: "CreateTransaction", Params: createParams})
	if resp.Error != nil {
		t.Fatalf("unexpected error on CreateTransaction: %+v", resp.Error)
	}

	// PerformTransaction
	resp = svc.HandlePaymeRPC(ctx, PaymeRPCRequest{ID: 3, Method: "PerformTransaction", Params: map[string]any{"id": "payme-tx-1"}})
	if resp.Error != nil || ord.PaymentStatus != domain.PaymentStatusPaid {
		t.Fatalf("perform failed: err=%+v status=%s", resp.Error, ord.PaymentStatus)
	}

	// CheckTransaction
	resp = svc.HandlePaymeRPC(ctx, PaymeRPCRequest{ID: 4, Method: "CheckTransaction", Params: map[string]any{"id": "payme-tx-1"}})
	if resp.Error != nil {
		t.Fatalf("check failed: %+v", resp.Error)
	}

	// CancelTransaction
	resp = svc.HandlePaymeRPC(ctx, PaymeRPCRequest{ID: 5, Method: "CancelTransaction", Params: map[string]any{"id": "payme-tx-1", "reason": float64(5)}})
	if resp.Error != nil || ord.PaymentStatus != domain.PaymentStatusRefunded {
		t.Fatalf("cancel failed: err=%+v status=%s", resp.Error, ord.PaymentStatus)
	}

	// Unknown method -> -32601
	resp = svc.HandlePaymeRPC(ctx, PaymeRPCRequest{ID: 6, Method: "UnknownMethod", Params: map[string]any{}})
	if resp.Error == nil || resp.Error.Code != -32601 {
		t.Fatalf("expected -32601 for unknown method, got %+v", resp.Error)
	}
}

func TestClickPrepareAndComplete(t *testing.T) {
	svc, _, ord := newTestPaymentsService()
	ord.PaymentMethod = domain.PaymentMethodClick
	ctx := context.Background()

	signTime := "2026-12-05 10:00:00"
	prepareRaw := fmt.Sprintf("1001cs1click-secret%s50000.000%s", ord.ID.String(), signTime)
	prepareSign := fmt.Sprintf("%x", md5.Sum([]byte(prepareRaw)))

	// Invalid sign -> -1
	badResp := svc.HandleClickPrepare(ctx, ClickFormRequest{
		ClickTransID: "1001", ServiceID: "cs1", MerchantTransID: ord.ID.String(),
		Amount: "50000.00", Action: "0", SignTime: signTime, SignString: "bad",
	})
	if badResp.Error != -1 {
		t.Fatalf("expected -1 for bad sign, got %+v", badResp)
	}

	prepResp := svc.HandleClickPrepare(ctx, ClickFormRequest{
		ClickTransID: "1001", ClickPaydocID: "9001", ServiceID: "cs1", MerchantTransID: ord.ID.String(),
		Amount: "50000.00", Action: "0", SignTime: signTime, SignString: prepareSign,
	})
	if prepResp.Error != 0 || prepResp.MerchantPrepareID == "" {
		t.Fatalf("click prepare failed: %+v", prepResp)
	}

	completeRaw := fmt.Sprintf("1001cs1click-secret%s%s50000.001%s", ord.ID.String(), prepResp.MerchantPrepareID, signTime)
	completeSign := fmt.Sprintf("%x", md5.Sum([]byte(completeRaw)))

	compResp := svc.HandleClickComplete(ctx, ClickFormRequest{
		ClickTransID: "1001", ClickPaydocID: "9001", ServiceID: "cs1", MerchantTransID: ord.ID.String(),
		MerchantPrepareID: prepResp.MerchantPrepareID, Amount: "50000.00",
		Action: "1", Error: "0", SignTime: signTime, SignString: completeSign,
	})
	if compResp.Error != 0 || ord.PaymentStatus != domain.PaymentStatusPaid {
		t.Fatalf("click complete failed: %+v status=%s", compResp, ord.PaymentStatus)
	}
}

func TestGenerateCheckoutLinkClientOwnership(t *testing.T) {
	svc, u, ord := newTestPaymentsService()
	ctx := context.Background()
	otherClient := uuid.New()

	if _, err := svc.GenerateCheckoutLink(ctx, CheckoutRequestDTO{
		OrderID:  ord.ID,
		Provider: domain.PaymentProviderPayme,
		ClientID: &otherClient,
	}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for non-owner client, got %v", err)
	}

	u.members.allowed = true
	if _, err := svc.GenerateCheckoutLink(ctx, CheckoutRequestDTO{
		OrderID:  ord.ID,
		Provider: domain.PaymentProviderPayme,
		ClientID: &otherClient,
	}); err != nil {
		t.Fatalf("expected retail point member to be allowed, got %v", err)
	}

	owner := ord.CreatedByID
	if _, err := svc.GenerateCheckoutLink(ctx, CheckoutRequestDTO{
		OrderID:  ord.ID,
		Provider: domain.PaymentProviderPayme,
		ClientID: &owner,
	}); err != nil {
		t.Fatalf("expected order creator to be allowed, got %v", err)
	}
}

func TestClickCompleteCancelledOrderRejected(t *testing.T) {
	svc, u, ord := newTestPaymentsService()
	ord.PaymentMethod = domain.PaymentMethodClick
	ctx := context.Background()

	signTime := "2026-12-05 10:00:00"
	prepareRaw := fmt.Sprintf("2001cs1click-secret%s50000.000%s", ord.ID.String(), signTime)
	prepareSign := fmt.Sprintf("%x", md5.Sum([]byte(prepareRaw)))

	prepResp := svc.HandleClickPrepare(ctx, ClickFormRequest{
		ClickTransID: "2001", ClickPaydocID: "9002", ServiceID: "cs1", MerchantTransID: ord.ID.String(),
		Amount: "50000.00", Action: "0", SignTime: signTime, SignString: prepareSign,
	})
	if prepResp.Error != 0 {
		t.Fatalf("click prepare failed: %+v", prepResp)
	}

	ord.Status = domain.OrderStatusCancelled

	completeRaw := fmt.Sprintf("2001cs1click-secret%s%s50000.001%s", ord.ID.String(), prepResp.MerchantPrepareID, signTime)
	completeSign := fmt.Sprintf("%x", md5.Sum([]byte(completeRaw)))

	compResp := svc.HandleClickComplete(ctx, ClickFormRequest{
		ClickTransID: "2001", ClickPaydocID: "9002", ServiceID: "cs1", MerchantTransID: ord.ID.String(),
		MerchantPrepareID: prepResp.MerchantPrepareID, Amount: "50000.00",
		Action: "1", Error: "0", SignTime: signTime, SignString: completeSign,
	})
	if compResp.Error != domain.ClickErrBadRequest {
		t.Fatalf("expected ClickErrBadRequest for cancelled order, got %+v", compResp)
	}
	if ord.PaymentStatus == domain.PaymentStatusPaid {
		t.Fatal("cancelled order must not be marked paid")
	}
	tx := u.pays.byProviderTx["2001"]
	if tx == nil || tx.State != domain.ClickStateCancelled {
		t.Fatalf("expected tx to be cancelled, got %+v", tx)
	}
}

func TestIdempotentRetryMismatchRejected(t *testing.T) {
	svc, _, ord := newTestPaymentsService()
	ctx := context.Background()

	resp := svc.HandlePaymeRPC(ctx, PaymeRPCRequest{
		ID: 1, Method: "CreateTransaction",
		Params: map[string]any{"id": "payme-tx-dup", "amount": float64(5000000), "account": map[string]any{"order_id": ord.ID.String()}},
	})
	if resp.Error != nil {
		t.Fatalf("initial create failed: %+v", resp.Error)
	}

	resp = svc.HandlePaymeRPC(ctx, PaymeRPCRequest{
		ID: 2, Method: "CreateTransaction",
		Params: map[string]any{"id": "payme-tx-dup", "amount": float64(1000000), "account": map[string]any{"order_id": ord.ID.String()}},
	})
	if resp.Error == nil || resp.Error.Code != domain.PaymeErrWrongAmount {
		t.Fatalf("expected PaymeErrWrongAmount on mismatched retry, got %+v", resp.Error)
	}

	ord.PaymentMethod = domain.PaymentMethodClick
	signTime := "2026-12-05 10:00:00"
	prepareRaw := fmt.Sprintf("3001cs1click-secret%s50000.000%s", ord.ID.String(), signTime)
	prepareSign := fmt.Sprintf("%x", md5.Sum([]byte(prepareRaw)))
	prepResp := svc.HandleClickPrepare(ctx, ClickFormRequest{
		ClickTransID: "3001", ClickPaydocID: "9003", ServiceID: "cs1", MerchantTransID: ord.ID.String(),
		Amount: "50000.00", Action: "0", SignTime: signTime, SignString: prepareSign,
	})
	if prepResp.Error != 0 {
		t.Fatalf("initial click prepare failed: %+v", prepResp)
	}

	badAmtRaw := fmt.Sprintf("3001cs1click-secret%s10000.000%s", ord.ID.String(), signTime)
	badAmtSign := fmt.Sprintf("%x", md5.Sum([]byte(badAmtRaw)))
	prepMismatch := svc.HandleClickPrepare(ctx, ClickFormRequest{
		ClickTransID: "3001", ClickPaydocID: "9003", ServiceID: "cs1", MerchantTransID: ord.ID.String(),
		Amount: "10000.00", Action: "0", SignTime: signTime, SignString: badAmtSign,
	})
	if prepMismatch.Error != domain.ClickErrWrongAmount {
		t.Fatalf("expected ClickErrWrongAmount on mismatched retry, got %+v", prepMismatch)
	}
}
