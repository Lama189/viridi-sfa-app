package http

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Lama189/viridi-sfa-app/backend/internal/config"
	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/security"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/analytics"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/auth"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/catalog"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/orders"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/payments"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/retail"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/visits"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
)

type httpEmpRepo struct {
	uow.EmployeeRepository
	items map[uuid.UUID]*domain.Employee
	phone map[string]*domain.Employee
}

func (r *httpEmpRepo) Add(_ context.Context, e *domain.Employee) error {
	r.items[e.ID] = e
	r.phone[e.Phone] = e
	return nil
}
func (r *httpEmpRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.Employee, error) {
	return r.items[id], nil
}
func (r *httpEmpRepo) GetByPhone(_ context.Context, p string) (*domain.Employee, error) {
	return r.phone[p], nil
}
func (r *httpEmpRepo) ExistsByPhone(_ context.Context, p string) (bool, error) {
	return r.phone[p] != nil, nil
}

type httpClientRepo struct {
	uow.ClientRepository
	items map[uuid.UUID]*domain.Client
	byTG  map[int64]*domain.Client
}

func (r *httpClientRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.Client, error) {
	return r.items[id], nil
}
func (r *httpClientRepo) GetByTelegramChatID(_ context.Context, chatID int64) (*domain.Client, error) {
	return r.byTG[chatID], nil
}

type httpMemberRepo struct {
	uow.RetailPointMemberRepository
}

func (r *httpMemberRepo) GetByClientID(_ context.Context, _ uuid.UUID) ([]*domain.RetailPointMember, error) {
	return nil, nil
}

type httpRPRepo struct {
	uow.RetailPointRepository
	items []*domain.RetailPoint
}

func (r *httpRPRepo) ListAll(_ context.Context, _ bool) ([]*domain.RetailPoint, error) {
	return r.items, nil
}

type httpCatRepo struct {
	uow.CategoryRepository
	items []*domain.Category
}

func (r *httpCatRepo) ListAll(_ context.Context, _ bool) ([]*domain.Category, error) {
	return r.items, nil
}

type httpPayRepo struct{ uow.PaymentRepository }

func (r *httpPayRepo) GetPaymeKey(_ context.Context) (*domain.PaymeKey, error) {
	return nil, nil
}

type httpRouterUOW struct {
	uow.UnitOfWork
	emps    *httpEmpRepo
	clients *httpClientRepo
	members *httpMemberRepo
	rps     *httpRPRepo
	cats    *httpCatRepo
	pays    *httpPayRepo
}

func (u *httpRouterUOW) Employees() uow.EmployeeRepository { return u.emps }
func (u *httpRouterUOW) Clients() uow.ClientRepository     { return u.clients }
func (u *httpRouterUOW) RetailPointMembers() uow.RetailPointMemberRepository {
	return u.members
}
func (u *httpRouterUOW) RetailPoints() uow.RetailPointRepository { return u.rps }
func (u *httpRouterUOW) Categories() uow.CategoryRepository      { return u.cats }
func (u *httpRouterUOW) Payments() uow.PaymentRepository         { return u.pays }

type httpRouterMgr struct{ u *httpRouterUOW }

func (m *httpRouterMgr) Do(_ context.Context, fn func(uow.UnitOfWork) error) error { return fn(m.u) }

func newTestRouter() (http.Handler, *httpRouterUOW, *security.Utils) {
	cfg := &config.Config{
		HTTP: config.HTTPConfig{CORSOrigins: []string{"*"}},
		Auth: config.AuthConfig{
			SecretKey:              "test-secret-key-32-chars-minimum!!",
			InviteCodeSecretKey:    "invite-secret-key-32-chars-min!!",
			AccessTokenExpireMin:   15,
			RefreshTokenExpireDays: 7,
		},
		B2C: config.B2CConfig{ServiceAPIKey: "b2c-secret-key"},
	}
	rp, _ := domain.NewRetailPoint("Point 1", "Tashkent", domain.ClientTypeB)
	tgID := int64(999111)
	cl := domain.NewClient("+998901112233", "TG User", nil, &tgID)
	u := &httpRouterUOW{
		emps:    &httpEmpRepo{items: map[uuid.UUID]*domain.Employee{}, phone: map[string]*domain.Employee{}},
		clients: &httpClientRepo{items: map[uuid.UUID]*domain.Client{cl.ID: cl}, byTG: map[int64]*domain.Client{tgID: cl}},
		members: &httpMemberRepo{},
		rps:     &httpRPRepo{items: []*domain.RetailPoint{rp}},
		cats:    &httpCatRepo{items: []*domain.Category{domain.NewCategory("Beverages")}},
		pays:    &httpPayRepo{},
	}
	mgr := &httpRouterMgr{u: u}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	sec := security.NewUtils(cfg.Auth)

	authSvc := auth.NewService(mgr, sec, "bot-token", logger)
	catSvc := catalog.NewService(mgr, nil, logger)
	retSvc := retail.NewService(mgr, sec, logger)
	ordSvc := orders.NewService(mgr, catSvc, logger)
	paySvc := payments.NewService(mgr, cfg.Payme, cfg.Click, cfg.Fiscal, nil, logger)
	visSvc := visits.NewService(mgr, nil, retSvc, 1, logger)
	anSvc := analytics.NewService(mgr, logger)

	h := NewRouter(RouterDeps{
		Config:       cfg,
		Logger:       logger,
		Security:     sec,
		AuthSvc:      authSvc,
		CatalogSvc:   catSvc,
		RetailSvc:    retSvc,
		OrdersSvc:    ordSvc,
		PaymentsSvc:  paySvc,
		VisitsSvc:    visSvc,
		AnalyticsSvc: anSvc,
	})
	return h, u, sec
}

func TestRouterHealthAndAuthAndB2C(t *testing.T) {
	h, u, sec := newTestRouter()

	// Health
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /health, got %d", rec.Code)
	}

	// Public categories
	req = httptest.NewRequest(http.MethodGet, "/api/v1/categories", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/v1/categories, got %d", rec.Code)
	}

	// Protected route without auth -> 401
	req = httptest.NewRequest(http.MethodGet, "/api/v1/orders/counters", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on /api/v1/orders/counters without auth, got %d", rec.Code)
	}

	// B2C retail points without key -> 401, with key -> 200
	req = httptest.NewRequest(http.MethodGet, "/api/v1/b2c/retail-points", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on /api/v1/b2c/retail-points without key, got %d", rec.Code)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/b2c/retail-points", nil)
	req.Header.Set("X-API-Key", "b2c-secret-key")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/v1/b2c/retail-points with key, got %d body=%s", rec.Code, rec.Body.String())
	}

	// Client by-telegram (used by telegram_bot)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/clients/by-telegram/999111", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/v1/clients/by-telegram/999111, got %d body=%s", rec.Code, rec.Body.String())
	}

	// Agent token cannot call admin-only /api/v1/visit-plans/generate-routes -> 403
	agent := domain.NewEmployee("+998901234567", "hash", "Agent", domain.EmployeeRoleAgent)
	_ = u.emps.Add(context.Background(), agent)
	tok, _ := sec.GenerateAccessToken(agent.ID.String(), map[string]any{"role": "agent", "user_type": "employee"})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/visit-plans/generate-routes", bytes.NewBufferString(`{}`))
	req.Header.Set("Authorization", "Bearer "+tok)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for agent on admin route, got %d", rec.Code)
	}

	// Employee /me succeeds
	req = httptest.NewRequest(http.MethodGet, "/api/v1/employees/me", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/v1/employees/me, got %d", rec.Code)
	}
	var me map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &me)
	if me["phone"] != "+998901234567" {
		t.Fatalf("unexpected /me response: %+v", me)
	}
}
