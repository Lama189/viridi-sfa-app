package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
)

type httpVisitRepo struct {
	uow.VisitRepository
	added []*domain.Visit
}

func (r *httpVisitRepo) ListByEmployee(_ context.Context, _ uuid.UUID, _ bool, _ int) ([]*domain.Visit, error) {
	return nil, nil
}
func (r *httpVisitRepo) Add(_ context.Context, v *domain.Visit) error {
	r.added = append(r.added, v)
	return nil
}

func TestStartVisitRetailPointSource(t *testing.T) {
	h, u, sec := newTestRouter()
	rpID := u.rps.items[0].ID.String()

	agent := domain.NewEmployee("+998900000020", "hash", "Agent", domain.EmployeeRoleAgent)
	_ = u.emps.Add(context.Background(), agent)
	tok, _ := sec.GenerateAccessToken(agent.ID.String(), map[string]any{"role": "agent", "user_type": "employee"})

	cases := []struct {
		name     string
		query    string
		body     string
		wantCode int
	}{
		{"query without body", "?retail_point_id=" + rpID, "", http.StatusCreated},
		{"query with empty json", "?retail_point_id=" + rpID, `{}`, http.StatusCreated},
		{"json body", "", `{"retail_point_id":"` + rpID + `"}`, http.StatusCreated},
		{"unknown retail point", "?retail_point_id=" + uuid.NewString(), "", http.StatusNotFound},
		{"invalid uuid", "?retail_point_id=bad", "", http.StatusBadRequest},
		{"missing everywhere", "", "", http.StatusBadRequest},
		{"empty json only", "", `{}`, http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			u.visits.added = nil
			req := httptest.NewRequest(http.MethodPost, "/api/v1/visits/start"+tc.query, strings.NewReader(tc.body))
			req.Header.Set("Authorization", "Bearer "+tok)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.wantCode {
				t.Fatalf("expected %d, got %d body=%s", tc.wantCode, rec.Code, rec.Body.String())
			}
			if tc.wantCode != http.StatusCreated {
				return
			}
			if len(u.visits.added) != 1 || u.visits.added[0].RetailPointID.String() != rpID || u.visits.added[0].EmployeeID != agent.ID {
				t.Fatalf("unexpected saved visits: %+v", u.visits.added)
			}
		})
	}
}
