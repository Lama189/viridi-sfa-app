package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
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
	statuses  []domain.OrderStatus
}

func (r *httpOrderRepo) Add(_ context.Context, o *domain.Order) error {
	r.added = append(r.added, o)
	return nil
}
func (r *httpOrderRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.Order, error) {
	for _, o := range r.added {
		if o.ID == id {
			return o, nil
		}
	}
	return nil, nil
}
func (r *httpOrderRepo) GetByIDHydrated(ctx context.Context, id uuid.UUID) (*domain.Order, error) {
	return r.GetByID(ctx, id)
}
func (r *httpOrderRepo) GetCountsByStatus(_ context.Context) (map[domain.OrderStatus]int, error) {
	counts := map[domain.OrderStatus]int{}
	for _, o := range r.added {
		counts[o.Status]++
	}
	return counts, nil
}
func (r *httpOrderRepo) Hydrate(_ context.Context, _ []*domain.Order) error { return nil }
func (r *httpOrderRepo) List(_ context.Context, statuses []domain.OrderStatus, _, _ int) ([]*domain.Order, error) {
	r.statuses = statuses
	return nil, nil
}
func (r *httpOrderRepo) ListByClient(_ context.Context, _ uuid.UUID, statuses []domain.OrderStatus) ([]*domain.Order, error) {
	r.statuses = statuses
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

func TestOrderListsFilterByStatuses(t *testing.T) {
	h, u, sec := newTestRouter()
	agent := domain.NewEmployee("+998900000012", "hash", "Agent", domain.EmployeeRoleAgent)
	_ = u.emps.Add(context.Background(), agent)
	agentTok, _ := sec.GenerateAccessToken(agent.ID.String(), map[string]any{"role": "agent", "user_type": "employee"})
	var clientID uuid.UUID
	for id := range u.clients.items {
		clientID = id
	}
	clientTok, _ := sec.GenerateAccessToken(clientID.String(), map[string]any{"user_type": "client"})

	for _, list := range []struct{ path, token string }{
		{"/api/v1/orders", agentTok},
		{"/api/v1/orders/client/my", clientTok},
	} {
		for _, tc := range []struct {
			query string
			want  []domain.OrderStatus
		}{
			{"", nil},
			{"?statuses=pending", []domain.OrderStatus{domain.OrderStatusPending}},
			{"?statuses=loaded&statuses=shipped", []domain.OrderStatus{domain.OrderStatusLoaded, domain.OrderStatusShipped}},
			{"?status=delivered", []domain.OrderStatus{domain.OrderStatusDelivered}},
		} {
			t.Run(list.path+tc.query, func(t *testing.T) {
				req := httptest.NewRequest(http.MethodGet, list.path+tc.query, nil)
				req.Header.Set("Authorization", "Bearer "+list.token)
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				if rec.Code != http.StatusOK {
					t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
				}
				if !slices.Equal(u.orders.statuses, tc.want) {
					t.Fatalf("expected statuses %v, got %v", tc.want, u.orders.statuses)
				}
			})
		}
	}
}

func TestOrderAccessForClient(t *testing.T) {
	h, u, sec := newTestRouter()
	agent := domain.NewEmployee("+998900000013", "hash", "Agent", domain.EmployeeRoleAgent)
	_ = u.emps.Add(context.Background(), agent)
	agentTok, _ := sec.GenerateAccessToken(agent.ID.String(), map[string]any{"role": "agent", "user_type": "employee"})
	var clientID uuid.UUID
	for id := range u.clients.items {
		clientID = id
	}
	clientTok, _ := sec.GenerateAccessToken(clientID.String(), map[string]any{"user_type": "client"})

	own := domain.NewOrder(uuid.New(), clientID, uuid.New(), nil)
	foreign := domain.NewOrder(uuid.New(), uuid.New(), uuid.New(), nil)
	u.orders.added = []*domain.Order{own, foreign}

	for _, tc := range []struct {
		name     string
		method   string
		id       uuid.UUID
		token    string
		isMember bool
		want     int
	}{
		{"own order", http.MethodGet, own.ID, clientTok, false, http.StatusOK},
		{"order of own retail point", http.MethodGet, foreign.ID, clientTok, true, http.StatusOK},
		{"foreign order", http.MethodGet, foreign.ID, clientTok, false, http.StatusForbidden},
		{"unknown order", http.MethodGet, uuid.New(), clientTok, false, http.StatusNotFound},
		{"employee", http.MethodGet, foreign.ID, agentTok, false, http.StatusOK},
		{"without token", http.MethodGet, own.ID, "", false, http.StatusUnauthorized},
		{"cancel foreign order", http.MethodDelete, foreign.ID, clientTok, false, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u.members.isMember = tc.isMember
			req := httptest.NewRequest(tc.method, "/api/v1/orders/"+tc.id.String(), nil)
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("expected %d, got %d body=%s", tc.want, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestOrderCountersCoverAllOrdersAndStatuses(t *testing.T) {
	h, u, sec := newTestRouter()
	admin := domain.NewEmployee("+998900000014", "hash", "Admin", domain.EmployeeRoleAdmin)
	_ = u.emps.Add(context.Background(), admin)
	tok, _ := sec.GenerateAccessToken(admin.ID.String(), map[string]any{"role": "admin", "user_type": "employee"})
	u.orders.added = []*domain.Order{
		domain.NewOrder(uuid.New(), uuid.New(), uuid.New(), nil),
		domain.NewOrder(uuid.New(), uuid.New(), uuid.New(), nil),
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/orders/counters", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var got map[string]int
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("status %d body=%s err=%v", rec.Code, rec.Body.String(), err)
	}
	if len(got) != 8 || got["pending"] != 2 || got["delivered"] != 0 {
		t.Fatalf("unexpected counters: %v", got)
	}
}
