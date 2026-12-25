package http

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/retail"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type RetailHandlers struct {
	svc *retail.Service
}

func NewRetailHandlers(svc *retail.Service) *RetailHandlers {
	return &RetailHandlers{svc: svc}
}

func (h *RetailHandlers) CreateRetailPoint(w http.ResponseWriter, r *http.Request) {
	emp := getEmployee(r.Context())
	var req retail.CreateRetailPointDTO
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	res, err := h.svc.CreateRetailPoint(r.Context(), emp.ID, req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"retail_point": res.RetailPoint,
		"invite_code":  res.InviteCode,
	})
}

func (h *RetailHandlers) BulkCreateRetailPoints(w http.ResponseWriter, r *http.Request) {
	emp := getEmployee(r.Context())
	var req struct {
		RetailPoints []retail.CreateRetailPointDTO `json:"retail_points"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	created, err := h.svc.BulkCreateRetailPoints(r.Context(), emp.ID, req.RetailPoints)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"created_count": len(created),
		"created":       created,
	})
}

func (h *RetailHandlers) ListRetailPoints(w http.ResponseWriter, r *http.Request) {
	onlyActive := r.URL.Query().Get("only_active") != "false"
	limit, offset, err := parsePagination(r)
	if err != nil {
		writeError(w, err)
		return
	}
	list, err := h.svc.ListRetailPointsPage(r.Context(), onlyActive, limit, offset)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *RetailHandlers) ListMyRetailPoints(w http.ResponseWriter, r *http.Request) {
	emp := getEmployee(r.Context())
	onlyActive := r.URL.Query().Get("only_active") != "false"
	list, err := h.svc.ListRetailPointsByEmployee(r.Context(), emp.ID, onlyActive)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *RetailHandlers) ListDebtors(w http.ResponseWriter, r *http.Request) {
	emp := getEmployee(r.Context())
	empID := &emp.ID
	if emp.Role == domain.EmployeeRoleAdmin {
		empID = nil
		if s := r.URL.Query().Get("employee_id"); s != "" {
			id, err := uuid.Parse(s)
			if err != nil {
				writeError(w, fmt.Errorf("%w: employee_id must be a UUID", domain.ErrValidation))
				return
			}
			empID = &id
		}
	}
	limit := 50
	offset := 0
	if l, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && l > 0 {
		limit = l
	}
	if o, err := strconv.Atoi(r.URL.Query().Get("offset")); err == nil && o >= 0 {
		offset = o
	}
	list, err := h.svc.ListDebtors(r.Context(), empID, limit, offset)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *RetailHandlers) GetRetailPoint(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "retail_point_id")
	if err != nil {
		writeError(w, err)
		return
	}
	rp, err := h.svc.GetRetailPoint(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rp)
}

func (h *RetailHandlers) GetRetailPointDetails(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "retail_point_id")
	if err != nil {
		writeError(w, err)
		return
	}
	d, err := h.svc.GetRetailPointDetails(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (h *RetailHandlers) UpdateRetailPoint(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "retail_point_id")
	if err != nil {
		writeError(w, err)
		return
	}
	var req retail.UpdateRetailPointDTO
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	rp, err := h.svc.UpdateRetailPoint(r.Context(), id, req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rp)
}

func (h *RetailHandlers) DeleteRetailPoint(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "retail_point_id")
	if err != nil {
		writeError(w, err)
		return
	}
	if err := h.svc.DeleteRetailPoint(r.Context(), id); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusNoContent, nil)
}

func (h *RetailHandlers) AssignEmployee(w http.ResponseWriter, r *http.Request) {
	rpID, err := parseUUIDParam(r, "retail_point_id")
	if err != nil {
		writeError(w, err)
		return
	}
	var req struct {
		EmployeeID uuid.UUID `json:"employee_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	a, err := h.svc.AssignEmployee(r.Context(), rpID, req.EmployeeID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (h *RetailHandlers) GetInviteCode(w http.ResponseWriter, r *http.Request) {
	rpID, err := parseUUIDParam(r, "retail_point_id")
	if err != nil {
		writeError(w, err)
		return
	}
	code, err := h.svc.GetInviteCode(r.Context(), rpID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"invite_code": code})
}

func (h *RetailHandlers) RegenerateInviteCode(w http.ResponseWriter, r *http.Request) {
	emp := getEmployee(r.Context())
	rpID, err := parseUUIDParam(r, "retail_point_id")
	if err != nil {
		writeError(w, err)
		return
	}
	code, err := h.svc.RegenerateInviteCode(r.Context(), rpID, emp.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"invite_code": code})
}

func (h *RetailHandlers) ActivateInviteCode(w http.ResponseWriter, r *http.Request) {
	cl := getClient(r.Context())
	var req struct {
		Code string `json:"code"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	m, err := h.svc.ActivateInviteCode(r.Context(), req.Code, cl.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, m)
}

func (h *RetailHandlers) ListMembers(w http.ResponseWriter, r *http.Request) {
	rpID, err := parseUUIDParam(r, "retail_point_id")
	if err != nil {
		writeError(w, err)
		return
	}
	list, err := h.svc.ListMembersByRetailPoint(r.Context(), rpID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *RetailHandlers) RemoveMember(w http.ResponseWriter, r *http.Request) {
	memberID, err := parseUUIDParam(r, "member_id")
	if err != nil {
		writeError(w, err)
		return
	}
	if err := h.svc.RemoveMember(r.Context(), memberID); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusNoContent, nil)
}

func resolveWeekWeekdayDate(now time.Time, week string, weekday int) (time.Time, error) {
	if weekday < 0 || weekday > 6 {
		return time.Time{}, fmt.Errorf("%w: invalid weekday", domain.ErrValidation)
	}
	today := time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day(), 0, 0, 0, 0, time.UTC)
	todayWD := (int(today.Weekday()) + 6) % 7
	currentMonday := today.AddDate(0, 0, -todayWD)

	var weekOffset int
	switch week {
	case "", "current":
		weekOffset = 0
	case "prev":
		weekOffset = -7
	case "next":
		weekOffset = 7
	default:
		return time.Time{}, fmt.Errorf("%w: week must be prev, current, or next", domain.ErrValidation)
	}
	return currentMonday.AddDate(0, 0, weekOffset+weekday), nil
}

func (h *RetailHandlers) ListRetailPointsByWeekday(w http.ResponseWriter, r *http.Request) {
	emp := getEmployee(r.Context())
	raw := chi.URLParam(r, "weekday")
	wd, err := strconv.Atoi(raw)
	if err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	planDate, err := resolveWeekWeekdayDate(time.Now().UTC(), r.URL.Query().Get("week"), wd)
	if err != nil {
		writeError(w, err)
		return
	}
	list, err := h.svc.ListRetailPointsByEmployeeAndPlanDate(r.Context(), emp.ID, planDate, true)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *RetailHandlers) LeaveRetailPointByClient(w http.ResponseWriter, r *http.Request) {
	clientID, err := parseUUIDParam(r, "client_id")
	if err != nil {
		writeError(w, err)
		return
	}
	if cl := getClient(r.Context()); cl != nil && cl.ID != clientID {
		writeError(w, domain.ErrForbidden)
		return
	}
	if err := h.svc.LeaveRetailPointByClient(r.Context(), clientID); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "success",
		"message": "Successfully left retail point",
	})
}

func (h *RetailHandlers) B2CListRetailPoints(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.ListActiveRetailPointsForB2C(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}
