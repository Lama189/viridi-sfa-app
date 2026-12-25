package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/security"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
)

type httpVisitPlanRepo struct {
	uow.VisitPlanRepository
	deletedFrom []*time.Time
}

func (r *httpVisitPlanRepo) DeleteAll(_ context.Context, fromDate *time.Time) error {
	r.deletedFrom = append(r.deletedFrom, fromDate)
	return nil
}

type httpAssignmentRepo struct {
	uow.RetailPointAssignmentRepository
}

func (r *httpAssignmentRepo) ClearEmployeeAssignments(_ context.Context, _ []uuid.UUID) error {
	return nil
}

type httpSalesReportRepo struct {
	uow.SalesReportRepository
	agentID *uuid.UUID
}

func (r *httpSalesReportRepo) GetAgentDailyReport(_ context.Context, agentID *uuid.UUID, _, _ time.Time) (*domain.DailyReport, error) {
	r.agentID = agentID
	return &domain.DailyReport{}, nil
}

func addEmployeeWithToken(u *httpRouterUOW, sec *security.Utils, phone string, role domain.EmployeeRole) (*domain.Employee, string) {
	e := domain.NewEmployee(phone, "hash", "Employee", role)
	_ = u.emps.Add(context.Background(), e)
	tok, _ := sec.GenerateAccessToken(e.ID.String(), map[string]any{"role": string(role), "user_type": "employee"})
	return e, tok
}

func serveWithToken(h http.Handler, method, path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestClearRoutesFromDate(t *testing.T) {
	h, u, sec := newTestRouter()
	_, tok := addEmployeeWithToken(u, sec, "+998900000030", domain.EmployeeRoleAdmin)
	const path = "/api/v1/visit-plans/clear-routes"

	today := time.Now().UTC().Truncate(24 * time.Hour)
	if rec := serveWithToken(h, http.MethodPost, path, tok); rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	if len(u.plans.deletedFrom) != 1 || u.plans.deletedFrom[0] == nil || u.plans.deletedFrom[0].Before(today) {
		t.Fatalf("without from_date only plans from today must be deleted, got %v", u.plans.deletedFrom)
	}

	u.plans.deletedFrom = nil
	if rec := serveWithToken(h, http.MethodPost, path+"?from_date=2026-12-01", tok); rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	want := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if len(u.plans.deletedFrom) != 1 || !u.plans.deletedFrom[0].Equal(want) {
		t.Fatalf("expected deletion from %v, got %v", want, u.plans.deletedFrom)
	}

	u.plans.deletedFrom = nil
	if rec := serveWithToken(h, http.MethodPost, path+"?from_date=01.12.2026", tok); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on malformed date, got %d", rec.Code)
	}
	if len(u.plans.deletedFrom) != 0 {
		t.Fatal("nothing must be deleted on malformed date")
	}
}

func TestDeleteRetailPointIsAdminOnly(t *testing.T) {
	h, u, sec := newTestRouter()
	path := "/api/v1/retail_points/" + u.rps.items[0].ID.String()

	for role, want := range map[domain.EmployeeRole]int{
		domain.EmployeeRoleAgent:           http.StatusForbidden,
		domain.EmployeeRoleWarehouseWorker: http.StatusForbidden,
		domain.EmployeeRoleAdmin:           http.StatusNoContent,
	} {
		u.rps.deleted = nil
		_, tok := addEmployeeWithToken(u, sec, "+99890-"+string(role), role)
		if rec := serveWithToken(h, http.MethodDelete, path, tok); rec.Code != want {
			t.Fatalf("%s: expected %d, got %d", role, want, rec.Code)
		}
		if deleted := len(u.rps.deleted) == 1; deleted != (want == http.StatusNoContent) {
			t.Fatalf("%s: unexpected deleted points %v", role, u.rps.deleted)
		}
	}
}

func TestDailyReportAgentScope(t *testing.T) {
	h, u, sec := newTestRouter()
	agent, agentTok := addEmployeeWithToken(u, sec, "+998900000031", domain.EmployeeRoleAgent)
	_, adminTok := addEmployeeWithToken(u, sec, "+998900000032", domain.EmployeeRoleAdmin)
	other := uuid.New()
	const path = "/api/v1/dashboard/daily-report"

	cases := []struct {
		name  string
		query string
		token string
		want  *uuid.UUID
	}{
		{"agent without agent_id", "", agentTok, &agent.ID},
		{"agent asks for another agent", "?agent_id=" + other.String(), agentTok, &agent.ID},
		{"admin asks for an agent", "?agent_id=" + other.String(), adminTok, &other},
		{"admin asks for everyone", "", adminTok, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if rec := serveWithToken(h, http.MethodGet, path+tc.query, tc.token); rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
			}
			got := u.reports.agentID
			if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
				t.Fatalf("expected agent %v, got %v", tc.want, got)
			}
		})
	}
}

// The requests have no body or an unknown id, so an allowed role gets past the
// role check to another error, and a forbidden one gets 403.
func TestStaffAccess(t *testing.T) {
	h, u, sec := newTestRouter()
	_, admin := addEmployeeWithToken(u, sec, "+998900000021", domain.EmployeeRoleAdmin)
	_, agent := addEmployeeWithToken(u, sec, "+998900000022", domain.EmployeeRoleAgent)
	_, worker := addEmployeeWithToken(u, sec, "+998900000023", domain.EmployeeRoleWarehouseWorker)

	const (
		adminOnly = iota
		warehouseStaff
		allStaff
	)
	for _, tc := range []struct {
		method, path string
		access       int
	}{
		{http.MethodPost, "/api/v1/stocks", adminOnly},
		{http.MethodPost, "/api/v1/stocks/replenish", warehouseStaff},
		{http.MethodPost, "/api/v1/stocks/write-off", warehouseStaff},
		{http.MethodPost, "/api/v1/stocks/adjust", allStaff},
		{http.MethodPost, "/api/v1/categories", adminOnly},
		{http.MethodPatch, "/api/v1/categories/bad", adminOnly},
		{http.MethodDelete, "/api/v1/categories/bad", adminOnly},
		{http.MethodPost, "/api/v1/products", adminOnly},
		{http.MethodPatch, "/api/v1/products/bad", adminOnly},
		{http.MethodDelete, "/api/v1/products/bad", adminOnly},
		{http.MethodPost, "/api/v1/warehouses", adminOnly},
		{http.MethodPatch, "/api/v1/warehouses/bad", adminOnly},
		{http.MethodGet, "/api/v1/warehouses/bad", allStaff},
		{http.MethodPost, "/api/v1/retail_points/bulk", adminOnly},
		{http.MethodPost, "/api/v1/employees/register", adminOnly},
		{http.MethodGet, "/api/v1/employees/bad", adminOnly},
	} {
		for _, user := range []struct {
			name, token string
			allowed     bool
		}{
			{"admin", admin, true},
			{"agent", agent, tc.access == allStaff},
			{"warehouse worker", worker, tc.access != adminOnly},
		} {
			t.Run(tc.method+" "+tc.path+" "+user.name, func(t *testing.T) {
				want := http.StatusForbidden
				if user.allowed {
					want = http.StatusBadRequest
				}
				if rec := serveWithToken(h, tc.method, tc.path, user.token); rec.Code != want {
					t.Fatalf("expected %d, got %d body=%s", want, rec.Code, rec.Body.String())
				}
			})
		}
	}

	if rec := serveWithToken(h, http.MethodGet, "/api/v1/employees", agent); rec.Code != http.StatusForbidden {
		t.Fatalf("agent must not list employees, got %d", rec.Code)
	}
	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/api/v1/employees/register"},
		{http.MethodGet, "/api/v1/warehouses"},
		{http.MethodGet, "/api/v1/warehouses/bad"},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s without a token: expected 401, got %d", tc.method, tc.path, rec.Code)
		}
	}
}

func TestListQueryParams(t *testing.T) {
	h, u, sec := newTestRouter()
	_, admin := addEmployeeWithToken(u, sec, "+998900000031", domain.EmployeeRoleAdmin)

	for _, tc := range []struct {
		query         string
		limit, offset int
	}{
		{"", 50, 0},
		{"?limit=20&offset=40", 20, 40},
	} {
		rec := serveWithToken(h, http.MethodGet, "/api/v1/retail_points"+tc.query, admin)
		if rec.Code != http.StatusOK || u.rps.limit != tc.limit || u.rps.offset != tc.offset {
			t.Fatalf("%q: code=%d limit=%d offset=%d", tc.query, rec.Code, u.rps.limit, u.rps.offset)
		}
	}

	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/retail_points?limit=201"},
		{http.MethodGet, "/api/v1/retail_points?offset=-1"},
		{http.MethodGet, "/api/v1/warehouses?is_active=maybe"},
		{http.MethodGet, "/api/v1/stocks/transactions?reference_id=bad"},
		{http.MethodPost, "/api/v1/visit-plans/generate-routes?from=yesterday"},
		{http.MethodPost, "/api/v1/visit-plans/generate-routes?from=yesterday&start=today"},
	} {
		if rec := serveWithToken(h, tc.method, tc.path, admin); rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: expected 400, got %d body=%s", tc.path, rec.Code, rec.Body.String())
		}
	}
}
