package http

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	return dec.Decode(dst)
}

func parseUUIDQuery(r *http.Request, name string) (*uuid.UUID, error) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return nil, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: %s must be a UUID", domain.ErrValidation, name)
	}
	return &id, nil
}

func parseTimeQuery(r *http.Request, name string, fallback time.Time) (time.Time, error) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return fallback, nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", time.DateTime, time.DateOnly} {
		if t, err := time.ParseInLocation(layout, raw, domain.BusinessLocation); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("%w: %s must be a date or a date with time", domain.ErrValidation, name)
}

func parsePagination(r *http.Request) (limit, offset int, err error) {
	limit = 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		limit, err = strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > 200 {
			return 0, 0, fmt.Errorf("%w: limit must be between 1 and 200", domain.ErrValidation)
		}
	}
	if raw := r.URL.Query().Get("offset"); raw != "" {
		offset, err = strconv.Atoi(raw)
		if err != nil || offset < 0 {
			return 0, 0, fmt.Errorf("%w: offset must not be negative", domain.ErrValidation)
		}
	}
	return limit, offset, nil
}

func parseUUIDParam(r *http.Request, name string) (uuid.UUID, error) {
	raw := chi.URLParam(r, name)
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, domain.ErrValidation
	}
	return id, nil
}

type errorRule struct {
	err    error
	status int
	detail string
}

var errorRules = []errorRule{
	{domain.ErrUnauthorized, http.StatusUnauthorized, "Unauthorized"},
	{domain.ErrForbidden, http.StatusForbidden, "Forbidden"},
	{domain.ErrUserNotFound, http.StatusNotFound, "User not found"},
	{domain.ErrEmployeeNotFound, http.StatusNotFound, "Employee not found"},
	{domain.ErrUserAlreadyExists, http.StatusConflict, "User already exists"},
	{domain.ErrInvalidPassword, http.StatusUnauthorized, "Invalid password"},
	{domain.ErrUserNotActive, http.StatusForbidden, "User is not active"},
	{domain.ErrClientHasOrders, http.StatusConflict, "Client has orders"},
	{domain.ErrInvalidInviteCode, http.StatusBadRequest, "Invalid invite code"},
	{domain.ErrMembershipNotFound, http.StatusNotFound, "Membership not found"},
	{domain.ErrMembershipAlreadyExists, http.StatusConflict, "Membership already exists"},
	{domain.ErrMediaNotFound, http.StatusNotFound, "Media not found"},
	{domain.ErrCategoryNotFound, http.StatusNotFound, "Category not found"},
	{domain.ErrRetailPointNotFound, http.StatusNotFound, "Retail point not found"},
	{domain.ErrRetailPointAlreadyExists, http.StatusConflict, "Retail point already exists"},
	{domain.ErrRetailPointInactive, http.StatusConflict, "Retail point is inactive"},
	{domain.ErrRetailPointAssignmentAlreadyExists, http.StatusConflict, "Retail point assignment already exists"},
	{domain.ErrRetailPointAssignmentNotFound, http.StatusNotFound, "Retail point assignment not found"},
	{domain.ErrDuplicateRetailPoint, http.StatusConflict, "Duplicate retail point in request"},
	{domain.ErrBulkCreateRetailPointsRequestEmpty, http.StatusBadRequest, "Bulk create request is empty"},
	{domain.ErrOrderNotFound, http.StatusNotFound, "Order not found"},
	{domain.ErrInvalidOrderStatus, http.StatusBadRequest, "Invalid order status"},
	{domain.ErrInvalidOrderState, http.StatusConflict, "Invalid order state"},
	{domain.ErrWarehouseNotFound, http.StatusNotFound, "Warehouse not found"},
	{domain.ErrWarehouseInactive, http.StatusConflict, "Warehouse is inactive"},
	{domain.ErrProductNotFound, http.StatusNotFound, "Product not found"},
	{domain.ErrProductInactive, http.StatusConflict, "Product is inactive"},
	{domain.ErrStockNotFound, http.StatusNotFound, "Stock not found"},
	{domain.ErrStockAlreadyExists, http.StatusConflict, "Stock already exists"},
	{domain.ErrInsufficientStock, http.StatusBadRequest, "Insufficient stock"},
	{domain.ErrInsufficientReservedStock, http.StatusBadRequest, "Insufficient reserved stock"},
	{domain.ErrInsufficientReservation, http.StatusBadRequest, "Insufficient reservation"},
	{domain.ErrReservationNotFound, http.StatusNotFound, "Reservation not found"},
	{domain.ErrVisitNotFound, http.StatusNotFound, "Visit not found"},
	{domain.ErrVisitNotActive, http.StatusConflict, "Visit is not active"},
	{domain.ErrVisitDebtNotFound, http.StatusNotFound, "Visit debt not found"},
	{domain.ErrVisitMediaNotFound, http.StatusNotFound, "Visit media not found"},
	{domain.ErrVisitMediaAlreadyAttached, http.StatusConflict, "Media is already attached to visit"},
	{domain.ErrEmployeeHasActiveVisit, http.StatusConflict, "Employee already has an active visit"},
	{domain.ErrVisitPlanNotFound, http.StatusNotFound, "Visit plan not found"},
	{domain.ErrVisitPlanAlreadyExists, http.StatusConflict, "Visit plan already exists for this date"},
	{domain.ErrInvalidEmployeesCount, http.StatusUnprocessableEntity, "Invalid employees count"},
	{domain.ErrNoActiveAgentsFound, http.StatusUnprocessableEntity, "No active agents found"},
	{domain.ErrNoActiveRetailPoints, http.StatusUnprocessableEntity, "No active retail points found"},
	{domain.ErrTerritoryClustersNotBuilt, http.StatusUnprocessableEntity, "Failed to build territory clusters"},
	{domain.ErrNotificationNotFound, http.StatusNotFound, "Notification not found"},
	{domain.ErrValidation, http.StatusBadRequest, "Validation error"},
}

func writeError(w http.ResponseWriter, err error) {
	var b2cErr *domain.B2CInsufficientStockError
	if errors.As(err, &b2cErr) {
		writeJSON(w, http.StatusConflict, map[string]any{
			"detail": map[string]any{
				"error":     "insufficient_stock",
				"message":   b2cErr.Message,
				"sku":       b2cErr.SKU,
				"requested": b2cErr.Requested,
				"available": b2cErr.Available,
				"items":     b2cErr.Items,
			},
		})
		return
	}

	for _, rule := range errorRules {
		if errors.Is(err, rule.err) {
			writeJSON(w, rule.status, map[string]any{
				"detail": err.Error(),
				"error":  rule.detail,
			})
			return
		}
	}

	writeJSON(w, http.StatusInternalServerError, map[string]any{
		"detail": "Internal server error",
	})
}
