package http

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/analytics"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/visits"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type VisitHandlers struct {
	visitsSvc    *visits.Service
	analyticsSvc *analytics.Service
}

func NewVisitHandlers(visitsSvc *visits.Service, analyticsSvc *analytics.Service) *VisitHandlers {
	return &VisitHandlers{visitsSvc: visitsSvc, analyticsSvc: analyticsSvc}
}

// --- Visits ---

func (h *VisitHandlers) StartVisit(w http.ResponseWriter, r *http.Request) {
	emp := getEmployee(r.Context())
	retailPointID, err := startVisitRetailPointID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	v, err := h.visitsSvc.StartVisit(r.Context(), emp.ID, retailPointID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, v)
}

func startVisitRetailPointID(r *http.Request) (uuid.UUID, error) {
	if raw := r.URL.Query().Get("retail_point_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return uuid.Nil, fmt.Errorf("%w: invalid retail_point_id", domain.ErrValidation)
		}
		return id, nil
	}
	var req struct {
		RetailPointID uuid.UUID `json:"retail_point_id"`
	}
	if err := decodeJSON(r, &req); err != nil || req.RetailPointID == uuid.Nil {
		return uuid.Nil, fmt.Errorf("%w: retail_point_id is required", domain.ErrValidation)
	}
	return req.RetailPointID, nil
}

func (h *VisitHandlers) FinishVisit(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "visit_id")
	if err != nil {
		writeError(w, err)
		return
	}
	v, err := h.visitsSvc.FinishVisit(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (h *VisitHandlers) CancelVisit(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "visit_id")
	if err != nil {
		writeError(w, err)
		return
	}
	v, err := h.visitsSvc.CancelVisit(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (h *VisitHandlers) ListVisits(w http.ResponseWriter, r *http.Request) {
	var empID, rpID *uuid.UUID
	var status *domain.VisitStatus
	if s := r.URL.Query().Get("employee_id"); s != "" {
		if id, err := uuid.Parse(s); err == nil {
			empID = &id
		}
	}
	if s := r.URL.Query().Get("retail_point_id"); s != "" {
		if id, err := uuid.Parse(s); err == nil {
			rpID = &id
		}
	}
	if s := r.URL.Query().Get("status"); s != "" {
		st := domain.VisitStatus(s)
		status = &st
	}
	list, err := h.visitsSvc.ListVisits(r.Context(), empID, rpID, status)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *VisitHandlers) GetVisitDetails(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "visit_id")
	if err != nil {
		writeError(w, err)
		return
	}
	d, err := h.visitsSvc.GetVisitDetails(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (h *VisitHandlers) AddDebt(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "visit_id")
	if err != nil {
		writeError(w, err)
		return
	}
	var req struct {
		Amount  decimal.Decimal `json:"amount"`
		Comment *string         `json:"comment"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	d, err := h.visitsSvc.AddVisitDebt(r.Context(), id, req.Amount, req.Comment)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, d)
}

func (h *VisitHandlers) AttachMedia(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "visit_id")
	if err != nil {
		writeError(w, err)
		return
	}
	var req struct {
		MediaID uuid.UUID `json:"media_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	vm, err := h.visitsSvc.AttachVisitMedia(r.Context(), id, req.MediaID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, vm)
}

func (h *VisitHandlers) DetachMedia(w http.ResponseWriter, r *http.Request) {
	visitID, err := parseUUIDParam(r, "visit_id")
	if err != nil {
		writeError(w, err)
		return
	}
	mediaID, err := parseUUIDParam(r, "media_id")
	if err != nil {
		writeError(w, err)
		return
	}
	if err := h.visitsSvc.DetachVisitMedia(r.Context(), visitID, mediaID); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusNoContent, nil)
}

func (h *VisitHandlers) ListVisitMedia(w http.ResponseWriter, r *http.Request) {
	visitID, err := parseUUIDParam(r, "visit_id")
	if err != nil {
		writeError(w, err)
		return
	}
	list, err := h.visitsSvc.ListVisitMedia(r.Context(), visitID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *VisitHandlers) ListRetailPointDebts(w http.ResponseWriter, r *http.Request) {
	rpID, err := parseUUIDParam(r, "retail_point_id")
	if err != nil {
		writeError(w, err)
		return
	}
	list, err := h.visitsSvc.ListVisitDebtsByRetailPoint(r.Context(), rpID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *VisitHandlers) UpdateDebt(w http.ResponseWriter, r *http.Request) {
	debtID, err := parseUUIDParam(r, "debt_id")
	if err != nil {
		writeError(w, err)
		return
	}
	var req struct {
		Amount  *decimal.Decimal `json:"amount"`
		Comment *string          `json:"comment"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	d, err := h.visitsSvc.UpdateVisitDebt(r.Context(), debtID, req.Amount, req.Comment)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (h *VisitHandlers) DeleteDebt(w http.ResponseWriter, r *http.Request) {
	debtID, err := parseUUIDParam(r, "debt_id")
	if err != nil {
		writeError(w, err)
		return
	}
	if err := h.visitsSvc.DeleteVisitDebt(r.Context(), debtID); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusNoContent, nil)
}

// --- Visit Plans & Routes ---

func (h *VisitHandlers) ListMyVisitPlans(w http.ResponseWriter, r *http.Request) {
	emp := getEmployee(r.Context())
	list, err := h.visitsSvc.ListVisitPlansByEmployee(r.Context(), emp.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *VisitHandlers) GetVisitPlanByID(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "plan_id")
	if err != nil {
		writeError(w, err)
		return
	}
	p, err := h.visitsSvc.GetVisitPlanByID(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (h *VisitHandlers) GetTodayVisitPlan(w http.ResponseWriter, r *http.Request) {
	emp := getEmployee(r.Context())
	p, err := h.visitsSvc.GetVisitPlanByEmployeeAndDate(r.Context(), emp.ID, time.Now().UTC().Truncate(24*time.Hour))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (h *VisitHandlers) GetVisitPlanByDate(w http.ResponseWriter, r *http.Request) {
	emp := getEmployee(r.Context())
	raw := chi.URLParam(r, "plan_date")
	planDate, err := time.Parse("2006-01-02", raw)
	if err != nil {
		// Fallback: if someone passes UUID plan_id, support it cleanly
		if id, uuidErr := uuid.Parse(raw); uuidErr == nil {
			p, err := h.visitsSvc.GetVisitPlanByID(r.Context(), id)
			if err != nil {
				writeError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, p)
			return
		}
		writeError(w, domain.ErrValidation)
		return
	}
	p, err := h.visitsSvc.GetVisitPlanByEmployeeAndDate(r.Context(), emp.ID, planDate)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (h *VisitHandlers) GenerateVisitPlanForEmployee(w http.ResponseWriter, r *http.Request) {
	var req struct {
		EmployeeID uuid.UUID `json:"employee_id"`
		PlanDate   string    `json:"plan_date"`
	}
	if err := decodeJSON(r, &req); err != nil || req.EmployeeID == uuid.Nil {
		writeError(w, domain.ErrValidation)
		return
	}
	planDate, err := time.Parse("2006-01-02", req.PlanDate)
	if err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	p, err := h.visitsSvc.GenerateVisitPlanForEmployee(r.Context(), req.EmployeeID, planDate)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (h *VisitHandlers) GenerateRoutes(w http.ResponseWriter, r *http.Request) {
	raw := r.URL.Query().Get("from")
	if raw == "" {
		raw = r.URL.Query().Get("start")
	}
	start := domain.RouteStartNextWeek
	if raw != "" {
		start = domain.RouteGenerationStart(raw)
	}
	switch start {
	case domain.RouteStartToday, domain.RouteStartTomorrow, domain.RouteStartNextWeek:
	default:
		writeError(w, fmt.Errorf("%w: from must be today, tomorrow or next_week", domain.ErrValidation))
		return
	}
	if err := h.visitsSvc.GenerateRoutes(r.Context(), start); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *VisitHandlers) ClearRoutes(w http.ResponseWriter, r *http.Request) {
	var fromDate *time.Time
	if s := r.URL.Query().Get("from_date"); s != "" {
		t, err := time.Parse("2006-01-02", s)
		if err != nil {
			writeError(w, fmt.Errorf("%w: from_date must be YYYY-MM-DD", domain.ErrValidation))
			return
		}
		fromDate = &t
	}
	if err := h.visitsSvc.ClearRoutes(r.Context(), fromDate); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// --- Notifications ---

func (h *VisitHandlers) ListNotifications(w http.ResponseWriter, r *http.Request) {
	emp := getEmployee(r.Context())
	onlyUnread := r.URL.Query().Get("only_unread") == "true"
	limit := 50
	offset := 0
	if l, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && l > 0 {
		limit = l
	}
	if o, err := strconv.Atoi(r.URL.Query().Get("offset")); err == nil && o >= 0 {
		offset = o
	}
	list, err := h.analyticsSvc.ListNotifications(r.Context(), emp.ID, onlyUnread, limit, offset)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *VisitHandlers) UnreadCount(w http.ResponseWriter, r *http.Request) {
	emp := getEmployee(r.Context())
	cnt, err := h.analyticsSvc.CountUnreadNotifications(r.Context(), emp.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"unread_count": cnt})
}

func (h *VisitHandlers) MarkNotificationRead(w http.ResponseWriter, r *http.Request) {
	emp := getEmployee(r.Context())
	id, err := parseUUIDParam(r, "notification_id")
	if err != nil {
		writeError(w, err)
		return
	}
	n, err := h.analyticsSvc.MarkNotificationAsRead(r.Context(), id, emp.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, n)
}

func (h *VisitHandlers) MarkAllNotificationsRead(w http.ResponseWriter, r *http.Request) {
	emp := getEmployee(r.Context())
	if err := h.analyticsSvc.MarkAllNotificationsAsRead(r.Context(), emp.ID); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *VisitHandlers) DeleteNotification(w http.ResponseWriter, r *http.Request) {
	emp := getEmployee(r.Context())
	id, err := parseUUIDParam(r, "notification_id")
	if err != nil {
		writeError(w, err)
		return
	}
	if err := h.analyticsSvc.DeleteNotification(r.Context(), id, emp.ID); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusNoContent, nil)
}

// --- Dashboard ---

func (h *VisitHandlers) EmployeeDashboard(w http.ResponseWriter, r *http.Request) {
	emp := getEmployee(r.Context())
	d, err := h.analyticsSvc.GetEmployeeDashboard(r.Context(), emp.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (h *VisitHandlers) DailyReport(w http.ResponseWriter, r *http.Request) {
	var agentID *uuid.UUID
	if s := r.URL.Query().Get("agent_id"); s != "" {
		if id, err := uuid.Parse(s); err == nil {
			agentID = &id
		}
	}
	if emp := getEmployee(r.Context()); emp.Role == domain.EmployeeRoleAgent {
		agentID = &emp.ID
	}
	now := time.Now().UTC()
	dateFrom := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	dateTo := dateFrom.Add(24*time.Hour - time.Nanosecond)
	if s := r.URL.Query().Get("date_from"); s != "" {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			dateFrom = t
		}
	}
	if s := r.URL.Query().Get("date_to"); s != "" {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			dateTo = t
		}
	}
	rep, err := h.analyticsSvc.GetAgentDailyReport(r.Context(), agentID, dateFrom, dateTo)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}
