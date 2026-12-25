package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
)

type httpOrderWarehouseRepo struct {
	uow.WarehouseRepository
	wh *domain.Warehouse
}

func (r *httpOrderWarehouseRepo) GetByID(_ context.Context, _ uuid.UUID) (*domain.Warehouse, error) {
	return r.wh, nil
}

type httpOrderProductRepo struct{ uow.ProductRepository }

func (r *httpOrderProductRepo) ListByIDs(_ context.Context, _ []uuid.UUID) ([]*domain.Product, error) {
	return nil, nil
}

type httpOrderRepo struct {
	uow.OrderRepository
	added     []*domain.Order
	hasOrders bool
}

func (r *httpOrderRepo) Add(_ context.Context, o *domain.Order) error {
	r.added = append(r.added, o)
	return nil
}
func (r *httpOrderRepo) Hydrate(_ context.Context, _ []*domain.Order) error { return nil }
func (r *httpOrderRepo) List(_ context.Context, _ []domain.OrderStatus, _, _ int) ([]*domain.Order, error) {
	return nil, nil
}
func (r *httpOrderRepo) ExistsByCreator(_ context.Context, _ uuid.UUID) (bool, error) {
	return r.hasOrders, nil
}

type httpOrderOutboxRepo struct{ uow.OutboxRepository }

func (r *httpOrderOutboxRepo) Add(_ context.Context, _ *domain.OutboxMessage) error { return nil }

func TestCreateOrderByEmployeeTakesCreatorFromToken(t *testing.T) {
	h, u, sec := newTestRouter()
	wh := domain.NewWarehouse("Main", nil)
	u.warehouses = &httpOrderWarehouseRepo{wh: wh}

	agent := domain.NewEmployee("+998900000010", "hash", "Agent", domain.EmployeeRoleAgent)
	_ = u.emps.Add(context.Background(), agent)
	tok, _ := sec.GenerateAccessToken(agent.ID.String(), map[string]any{"role": "agent", "user_type": "employee"})

	var clientID uuid.UUID
	for id := range u.clients.items {
		clientID = id
	}

	body, _ := json.Marshal(map[string]any{
		"warehouse_id":    wh.ID,
		"retail_point_id": u.rps.items[0].ID,
		"created_by_id":   clientID,
		"items":           []any{},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/orders", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d body=%s", rec.Code, rec.Body.String())
	}
	if len(u.orders.added) != 1 || u.orders.added[0].CreatedByID != agent.ID {
		t.Fatalf("expected one order created by %s, got %+v", agent.ID, u.orders.added)
	}
}

func TestDeleteClientWithOrdersReturnsConflict(t *testing.T) {
	h, u, sec := newTestRouter()
	u.orders.hasOrders = true

	admin := domain.NewEmployee("+998900000011", "hash", "Admin", domain.EmployeeRoleAdmin)
	_ = u.emps.Add(context.Background(), admin)
	tok, _ := sec.GenerateAccessToken(admin.ID.String(), map[string]any{"role": "admin", "user_type": "employee"})

	var clientID uuid.UUID
	for id := range u.clients.items {
		clientID = id
	}
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/clients/"+clientID.String(), nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d body=%s", rec.Code, rec.Body.String())
	}
}
