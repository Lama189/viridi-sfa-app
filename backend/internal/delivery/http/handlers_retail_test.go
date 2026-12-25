package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
)

func TestDebtorsEmployeeFilter(t *testing.T) {
	h, u, sec := newTestRouter()
	admin := domain.NewEmployee("+998900000015", "hash", "Admin", domain.EmployeeRoleAdmin)
	agent := domain.NewEmployee("+998900000016", "hash", "Agent", domain.EmployeeRoleAgent)
	other := uuid.New()

	for _, tc := range []struct {
		name  string
		user  *domain.Employee
		query string
		code  int
		want  *uuid.UUID
	}{
		{"admin sees everyone", admin, "", http.StatusOK, nil},
		{"admin picks an employee", admin, "?employee_id=" + other.String(), http.StatusOK, &other},
		{"admin sends a bad id", admin, "?employee_id=abc", http.StatusBadRequest, nil},
		{"agent sees own points", agent, "", http.StatusOK, &agent.ID},
		{"agent cannot pick another one", agent, "?employee_id=" + other.String(), http.StatusOK, &agent.ID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u.rps.debtorsEmployee = nil
			_ = u.emps.Add(context.Background(), tc.user)
			tok, _ := sec.GenerateAccessToken(tc.user.ID.String(), map[string]any{"role": string(tc.user.Role), "user_type": "employee"})
			req := httptest.NewRequest(http.MethodGet, "/api/v1/retail_points/debtors"+tc.query, nil)
			req.Header.Set("Authorization", "Bearer "+tok)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.code {
				t.Fatalf("expected %d, got %d body=%s", tc.code, rec.Code, rec.Body.String())
			}
			got := u.rps.debtorsEmployee
			if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
				t.Fatalf("expected employee %v, got %v", tc.want, got)
			}
		})
	}
}
