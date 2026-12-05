package http

import (
	"context"
	"net/http"
	"strconv"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/orders"
	"github.com/google/uuid"
)

type OrderHandlers struct {
	svc *orders.Service
}

func NewOrderHandlers(svc *orders.Service) *OrderHandlers {
	return &OrderHandlers{svc: svc}
}

func (h *OrderHandlers) CreateOrderByEmployee(w http.ResponseWriter, r *http.Request) {
	emp := getEmployee(r.Context())
	var req orders.CreateOrderDTO
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	if req.CreatedByID == uuid.Nil && emp != nil {
		req.CreatedByID = emp.ID
	}
	o, err := h.svc.CreateOrder(r.Context(), req, domain.ActorEmployee)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, o)
}

func (h *OrderHandlers) CreateOrderByClient(w http.ResponseWriter, r *http.Request) {
	cl := getClient(r.Context())
	var req orders.CreateOrderDTO
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	req.CreatedByID = cl.ID
	o, err := h.svc.CreateOrder(r.Context(), req, domain.ActorClient)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, o)
}

func (h *OrderHandlers) ListOrders(w http.ResponseWriter, r *http.Request) {
	limit := 50
	offset := 0
	if l, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && l > 0 {
		limit = l
	}
	if o, err := strconv.Atoi(r.URL.Query().Get("offset")); err == nil && o >= 0 {
		offset = o
	}
	var statuses []domain.OrderStatus
	for _, s := range r.URL.Query()["status"] {
		statuses = append(statuses, domain.OrderStatus(s))
	}
	list, err := h.svc.ListOrders(r.Context(), statuses, limit, offset)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *OrderHandlers) ListMyClientOrders(w http.ResponseWriter, r *http.Request) {
	cl := getClient(r.Context())
	var statuses []domain.OrderStatus
	for _, s := range r.URL.Query()["status"] {
		statuses = append(statuses, domain.OrderStatus(s))
	}
	list, err := h.svc.ListOrdersByClient(r.Context(), cl.ID, statuses)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *OrderHandlers) GetOrder(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "order_id")
	if err != nil {
		writeError(w, err)
		return
	}
	o, err := h.svc.GetOrder(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (h *OrderHandlers) Transition(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		emp := getEmployee(r.Context())
		id, err := parseUUIDParam(r, "order_id")
		if err != nil {
			writeError(w, err)
			return
		}
		var visitID *uuid.UUID
		if r.ContentLength > 0 {
			var body struct {
				VisitID *uuid.UUID `json:"visit_id"`
			}
			if err := decodeJSON(r, &body); err == nil {
				visitID = body.VisitID
			}
		}
		o, err := h.svc.TransitionOrderStatus(r.Context(), id, emp.ID, action, visitID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, o)
	}
}

func (h *OrderHandlers) MarkOrderPaid(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "order_id")
	if err != nil {
		writeError(w, err)
		return
	}
	var ref *string
	if r.ContentLength > 0 {
		var body struct {
			PaymentRef *string `json:"payment_ref"`
		}
		if err := decodeJSON(r, &body); err == nil {
			ref = body.PaymentRef
		}
	}
	o, err := h.svc.MarkOrderPaid(r.Context(), id, ref)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (h *OrderHandlers) GetOrdersCounters(w http.ResponseWriter, r *http.Request) {
	emp := getEmployee(r.Context())
	var empID *uuid.UUID
	if emp != nil {
		empID = &emp.ID
	}
	counts, err := h.svc.GetCountsByStatus(r.Context(), empID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, counts)
}

func (h *OrderHandlers) LoadTodayOrders(w http.ResponseWriter, r *http.Request) {
	emp := getEmployee(r.Context())
	list, err := h.svc.LoadTodayOrders(r.Context(), emp.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *OrderHandlers) CancelOrderByClient(w http.ResponseWriter, r *http.Request) {
	cl := getClient(r.Context())
	if cl == nil {
		writeError(w, domain.ErrUnauthorized)
		return
	}
	orderID, err := parseUUIDParam(r, "order_id")
	if err != nil {
		writeError(w, err)
		return
	}
	if _, err := h.svc.CancelOrderForClient(r.Context(), orderID, cl.ID); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusNoContent, nil)
}

func parseOrderStatuses(r *http.Request) []domain.OrderStatus {
	var statuses []domain.OrderStatus
	for _, s := range append(r.URL.Query()["statuses"], r.URL.Query()["status"]...) {
		if s != "" {
			statuses = append(statuses, domain.OrderStatus(s))
		}
	}
	return statuses
}

func (h *OrderHandlers) ListOrdersByClientID(w http.ResponseWriter, r *http.Request) {
	clientID, err := parseUUIDParam(r, "client_id")
	if err != nil {
		writeError(w, err)
		return
	}
	if cl := getClient(r.Context()); cl != nil && cl.ID != clientID {
		writeError(w, domain.ErrForbidden)
		return
	}
	list, err := h.svc.ListOrdersByClient(r.Context(), clientID, parseOrderStatuses(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *OrderHandlers) ListOrdersByClientRetailPoint(w http.ResponseWriter, r *http.Request) {
	clientID, err := parseUUIDParam(r, "client_id")
	if err != nil {
		writeError(w, err)
		return
	}
	if cl := getClient(r.Context()); cl != nil && cl.ID != clientID {
		writeError(w, domain.ErrForbidden)
		return
	}
	list, err := h.svc.ListOrdersByClientRetailPoint(r.Context(), clientID, parseOrderStatuses(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *OrderHandlers) ListOrdersByRetailPoint(w http.ResponseWriter, r *http.Request) {
	rpID, err := parseUUIDParam(r, "retail_point_id")
	if err != nil {
		writeError(w, err)
		return
	}
	list, err := h.svc.ListOrdersByRetailPoint(r.Context(), rpID, parseOrderStatuses(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// --- B2C Integration ---

func (h *OrderHandlers) B2CCheckStocks(w http.ResponseWriter, r *http.Request) {
	var req struct {
		WarehouseID uuid.UUID `json:"warehouse_id"`
		SKUs        []string  `json:"skus"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	res, err := h.svc.B2CCheckStocks(r.Context(), req.WarehouseID, req.SKUs)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *OrderHandlers) B2CReserveStocks(w http.ResponseWriter, r *http.Request) {
	h.b2cStockOp(w, r, h.svc.B2CReserveStocks)
}

func (h *OrderHandlers) B2CCommitStocks(w http.ResponseWriter, r *http.Request) {
	h.b2cStockOp(w, r, h.svc.B2CCommitStocks)
}

func (h *OrderHandlers) B2CReleaseStocks(w http.ResponseWriter, r *http.Request) {
	h.b2cStockOp(w, r, h.svc.B2CReleaseStocks)
}

func (h *OrderHandlers) b2cStockOp(
	w http.ResponseWriter,
	r *http.Request,
	fn func(ctx context.Context, warehouseID, referenceID uuid.UUID, items []orders.B2CSKUItem) (*orders.B2CStockOpResult, error),
) {
	var req struct {
		WarehouseID uuid.UUID           `json:"warehouse_id"`
		ReferenceID uuid.UUID           `json:"reference_id"`
		Items       []orders.B2CSKUItem `json:"items"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	res, err := fn(r.Context(), req.WarehouseID, req.ReferenceID, req.Items)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
