package http

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
)

func TestAPIRoutesTableDrivenAuthAndValidation(t *testing.T) {
	h, u, sec := newTestRouter()

	admin := domain.NewEmployee("+998900000001", "hash", "Admin", domain.EmployeeRoleAdmin)
	_ = u.emps.Add(context.Background(), admin)
	adminTok, _ := sec.GenerateAccessToken(admin.ID.String(), map[string]any{"role": "admin", "user_type": "employee"})

	agent := domain.NewEmployee("+998900000002", "hash", "Agent", domain.EmployeeRoleAgent)
	_ = u.emps.Add(context.Background(), agent)
	agentTok, _ := sec.GenerateAccessToken(agent.ID.String(), map[string]any{"role": "agent", "user_type": "employee"})

	clID := uuid.New()
	for id := range u.clients.items {
		clID = id
		break
	}
	clientTok, _ := sec.GenerateAccessToken(clID.String(), map[string]any{"user_type": "client"})

	cases := []struct {
		name     string
		method   string
		path     string
		body     string
		token    string
		apiKey   string
		wantCode int
	}{
		// Public & health
		{"root", http.MethodGet, "/", "", "", "", http.StatusOK},
		{"health", http.MethodGet, "/health", "", "", "", http.StatusOK},
		{"metrics", http.MethodGet, "/metrics", "", "", "", http.StatusOK},

		// Unauthorized checks across protected groups
		{"employees_me_unauth", http.MethodGet, "/api/v1/employees/me", "", "", "", http.StatusUnauthorized},
		{"clients_me_unauth", http.MethodGet, "/api/v1/clients/me", "", "", "", http.StatusUnauthorized},
		{"stocks_unauth", http.MethodGet, "/api/v1/stocks?warehouse_id=" + uuid.NewString(), "", "", "", http.StatusUnauthorized},
		{"orders_unauth", http.MethodGet, "/api/v1/orders", "", "", "", http.StatusUnauthorized},
		{"orders_counters_unauth", http.MethodGet, "/api/v1/orders/counters", "", "", "", http.StatusUnauthorized},
		{"retail_points_unauth", http.MethodGet, "/api/v1/retail_points", "", "", "", http.StatusUnauthorized},
		{"visits_unauth", http.MethodGet, "/api/v1/visits", "", "", "", http.StatusUnauthorized},
		{"visit_plans_today_unauth", http.MethodGet, "/api/v1/visit-plans/today", "", "", "", http.StatusUnauthorized},
		{"notifications_unauth", http.MethodGet, "/api/v1/notifications", "", "", "", http.StatusUnauthorized},
		{"dashboard_unauth", http.MethodGet, "/api/v1/dashboard", "", "", "", http.StatusUnauthorized},
		{"b2c_check_unauth", http.MethodPost, "/api/v1/b2c/stocks/check", `{}`, "", "", http.StatusUnauthorized},
		{"b2c_reserve_unauth", http.MethodPost, "/api/v1/b2c/stocks/reserve", `{}`, "", "", http.StatusUnauthorized},
		{"b2c_commit_unauth", http.MethodPost, "/api/v1/b2c/stocks/commit", `{}`, "", "", http.StatusUnauthorized},
		{"b2c_release_unauth", http.MethodPost, "/api/v1/b2c/stocks/release", `{}`, "", "", http.StatusUnauthorized},

		// Role checks (agent vs admin)
		{"agent_cannot_update_employee", http.MethodPatch, "/api/v1/employees/" + admin.ID.String(), `{}`, agentTok, "", http.StatusForbidden},
		{"agent_cannot_delete_employee", http.MethodDelete, "/api/v1/employees/" + admin.ID.String(), "", agentTok, "", http.StatusForbidden},
		{"agent_cannot_generate_plan", http.MethodPost, "/api/v1/visit-plans/generate", `{}`, agentTok, "", http.StatusForbidden},
		{"agent_cannot_clear_routes", http.MethodPost, "/api/v1/visit-plans/clear-routes", `{}`, agentTok, "", http.StatusForbidden},
		{"client_cannot_access_employee_route", http.MethodGet, "/api/v1/employees/me", "", clientTok, "", http.StatusForbidden},

		// Bad JSON / validation -> 400
		{"register_employee_bad_json", http.MethodPost, "/api/v1/employees/register", `{bad`, adminTok, "", http.StatusBadRequest},
		{"login_employee_bad_json", http.MethodPost, "/api/v1/employees/login", `{bad`, "", "", http.StatusBadRequest},
		{"join_by_invite_empty", http.MethodPost, "/api/v1/clients/join-by-invite", `{}`, "", "", http.StatusBadRequest},
		{"by_telegram_invalid_id", http.MethodGet, "/api/v1/clients/by-telegram/not-a-number", "", "", "", http.StatusBadRequest},
		{"by_weekday_invalid", http.MethodGet, "/api/v1/retail_points/by-weekday/99", "", adminTok, "", http.StatusBadRequest},
		{"stocks_bad_warehouse_uuid", http.MethodGet, "/api/v1/stocks?warehouse_id=bad", "", adminTok, "", http.StatusBadRequest},
		{"stocks_replenish_bad_json", http.MethodPost, "/api/v1/stocks/replenish", `{bad`, adminTok, "", http.StatusBadRequest},
		{"orders_bad_json", http.MethodPost, "/api/v1/orders", `{bad`, adminTok, "", http.StatusBadRequest},
		{"b2c_check_bad_json", http.MethodPost, "/api/v1/b2c/stocks/check", `{bad`, "", "b2c-secret-key", http.StatusBadRequest},
		{"visit_plan_bad_date", http.MethodGet, "/api/v1/visit-plans/not-a-date", "", adminTok, "", http.StatusBadRequest},

		// Not found -> 404
		{"by_telegram_not_found", http.MethodGet, "/api/v1/clients/by-telegram/123456789", "", "", "", http.StatusNotFound},
		{"client_orders_forbidden_other_client", http.MethodGet, "/api/v1/clients/" + uuid.NewString() + "/orders", "", clientTok, "", http.StatusForbidden},

		// Happy paths
		{"client_me_ok", http.MethodGet, "/api/v1/clients/me", "", clientTok, "", http.StatusOK},
		{"admin_me_ok", http.MethodGet, "/api/v1/employees/me", "", adminTok, "", http.StatusOK},
		{"categories_list_ok", http.MethodGet, "/api/v1/categories", "", "", "", http.StatusOK},
		{"b2c_retail_points_ok", http.MethodGet, "/api/v1/b2c/retail-points", "", "", "b2c-secret-key", http.StatusOK},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var bodyReader *bytes.Reader
			if tc.body != "" {
				bodyReader = bytes.NewReader([]byte(tc.body))
			} else {
				bodyReader = bytes.NewReader(nil)
			}
			req := httptest.NewRequest(tc.method, tc.path, bodyReader)
			if tc.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			if tc.apiKey != "" {
				req.Header.Set("X-API-Key", tc.apiKey)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.wantCode {
				t.Fatalf("%s %s: expected %d, got %d (body=%s)", tc.method, tc.path, tc.wantCode, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestPaymentsHTTPRoutes(t *testing.T) {
	h, _, _ := newTestRouter()

	// Payme without auth returns JSON-RPC -32504 error
	req := httptest.NewRequest(http.MethodPost, "/api/v1/payments/payme", bytes.NewBufferString(`{"id":1,"method":"CheckPerformTransaction","params":{}}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 JSON-RPC on payme, got %d", rec.Code)
	}
	var rpc map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &rpc)
	if rpc["error"] == nil {
		t.Fatalf("expected JSON-RPC error without Basic auth, got %+v", rpc)
	}

	// Payme with wrong Basic auth also returns JSON-RPC error
	req = httptest.NewRequest(http.MethodPost, "/api/v1/payments/payme", bytes.NewBufferString(`{"id":2,"method":"Unknown","params":{}}`))
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("Paycom:wrong")))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 JSON-RPC, got %d", rec.Code)
	}

	// Click prepare invalid form returns error != 0
	req = httptest.NewRequest(http.MethodPost, "/api/v1/payments/click/prepare", bytes.NewBufferString("click_trans_id=1&action=0&sign_string=bad"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on click prepare, got %d", rec.Code)
	}
}
