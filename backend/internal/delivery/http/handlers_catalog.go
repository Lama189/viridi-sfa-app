package http

import (
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/catalog"
	"github.com/google/uuid"
)

type CatalogHandlers struct {
	svc *catalog.Service
}

func NewCatalogHandlers(svc *catalog.Service) *CatalogHandlers {
	return &CatalogHandlers{svc: svc}
}

// --- Categories ---

func (h *CatalogHandlers) CreateCategory(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	cat, err := h.svc.CreateCategory(r.Context(), req.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, cat)
}

func (h *CatalogHandlers) ListCategories(w http.ResponseWriter, r *http.Request) {
	onlyActive := r.URL.Query().Get("only_active") != "false"
	list, err := h.svc.ListCategories(r.Context(), onlyActive)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *CatalogHandlers) GetCategory(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "category_id")
	if err != nil {
		writeError(w, err)
		return
	}
	cat, err := h.svc.GetCategory(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cat)
}

func (h *CatalogHandlers) UpdateCategory(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "category_id")
	if err != nil {
		writeError(w, err)
		return
	}
	var req struct {
		Name     *string `json:"name"`
		IsActive *bool   `json:"is_active"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	cat, err := h.svc.UpdateCategory(r.Context(), id, req.Name, req.IsActive)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cat)
}

func (h *CatalogHandlers) DeleteCategory(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "category_id")
	if err != nil {
		writeError(w, err)
		return
	}
	if err := h.svc.DeleteCategory(r.Context(), id); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusNoContent, nil)
}

// --- Warehouses ---

func (h *CatalogHandlers) CreateWarehouse(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name    string  `json:"name"`
		Address *string `json:"address"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	wh, err := h.svc.CreateWarehouse(r.Context(), req.Name, req.Address)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, wh)
}

func (h *CatalogHandlers) ListWarehouses(w http.ResponseWriter, r *http.Request) {
	active := true
	isActive := &active
	if raw := r.URL.Query().Get("is_active"); raw != "" {
		v, err := strconv.ParseBool(raw)
		if err != nil {
			writeError(w, fmt.Errorf("%w: is_active must be true or false", domain.ErrValidation))
			return
		}
		isActive = &v
	} else if r.URL.Query().Get("only_active") == "false" {
		isActive = nil
	}
	list, err := h.svc.ListWarehouses(r.Context(), isActive)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *CatalogHandlers) GetWarehouse(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "warehouse_id")
	if err != nil {
		writeError(w, err)
		return
	}
	wh, err := h.svc.GetWarehouse(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, wh)
}

func (h *CatalogHandlers) UpdateWarehouse(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "warehouse_id")
	if err != nil {
		writeError(w, err)
		return
	}
	var req struct {
		Name     *string `json:"name"`
		Address  *string `json:"address"`
		IsActive *bool   `json:"is_active"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	wh, err := h.svc.UpdateWarehouse(r.Context(), id, req.Name, req.Address, req.IsActive)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, wh)
}

// --- Products ---

func (h *CatalogHandlers) CreateProduct(w http.ResponseWriter, r *http.Request) {
	var req catalog.CreateProductDTO
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	p, err := h.svc.CreateProduct(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (h *CatalogHandlers) ListProducts(w http.ResponseWriter, r *http.Request) {
	onlyActive := r.URL.Query().Get("only_active") != "false"
	list, err := h.svc.ListProducts(r.Context(), onlyActive)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *CatalogHandlers) GetProduct(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "product_id")
	if err != nil {
		writeError(w, err)
		return
	}
	p, err := h.svc.GetProduct(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (h *CatalogHandlers) UpdateProduct(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "product_id")
	if err != nil {
		writeError(w, err)
		return
	}
	var req catalog.UpdateProductDTO
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	p, err := h.svc.UpdateProduct(r.Context(), id, req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (h *CatalogHandlers) DeleteProduct(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "product_id")
	if err != nil {
		writeError(w, err)
		return
	}
	if err := h.svc.DeleteProduct(r.Context(), id); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusNoContent, nil)
}

// --- Stocks ---

func (h *CatalogHandlers) CreateStock(w http.ResponseWriter, r *http.Request) {
	var req struct {
		WarehouseID uuid.UUID `json:"warehouse_id"`
		ProductID   uuid.UUID `json:"product_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	st, err := h.svc.CreateStock(r.Context(), req.WarehouseID, req.ProductID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, st)
}

func (h *CatalogHandlers) IncreaseStock(w http.ResponseWriter, r *http.Request) {
	emp := getEmployee(r.Context())
	var req catalog.StockOperationDTO
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	req.ActorType = domain.ActorEmployee
	if emp != nil {
		req.CreatedByID = &emp.ID
	}
	if req.ReferenceType == "" {
		req.ReferenceType = domain.StockRefReceipt
	}
	st, err := h.svc.IncreaseStock(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (h *CatalogHandlers) AdjustStock(w http.ResponseWriter, r *http.Request) {
	emp := getEmployee(r.Context())
	var req struct {
		WarehouseID uuid.UUID  `json:"warehouse_id"`
		ProductID   uuid.UUID  `json:"product_id"`
		NewQuantity int        `json:"new_quantity"`
		ReferenceID *uuid.UUID `json:"reference_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	op := catalog.StockOperationDTO{
		WarehouseID: req.WarehouseID,
		ProductID:   req.ProductID,
		ReferenceID: req.ReferenceID,
		ActorType:   domain.ActorEmployee,
	}
	if emp != nil {
		op.CreatedByID = &emp.ID
	}
	st, err := h.svc.AdjustStock(r.Context(), op, req.NewQuantity)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (h *CatalogHandlers) WriteOffStock(w http.ResponseWriter, r *http.Request) {
	emp := getEmployee(r.Context())
	var req catalog.StockOperationDTO
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	req.ActorType = domain.ActorEmployee
	if emp != nil {
		req.CreatedByID = &emp.ID
	}
	st, err := h.svc.WriteOffStock(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (h *CatalogHandlers) GetStocksByWarehouse(w http.ResponseWriter, r *http.Request) {
	var whID uuid.UUID
	var err error
	if q := r.URL.Query().Get("warehouse_id"); q != "" {
		whID, err = uuid.Parse(q)
		if err != nil {
			writeError(w, domain.ErrValidation)
			return
		}
	} else {
		whID, err = parseUUIDParam(r, "warehouse_id")
		if err != nil {
			writeError(w, err)
			return
		}
	}
	list, err := h.svc.GetStocksByWarehouse(r.Context(), whID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *CatalogHandlers) ListStockTransactions(w http.ResponseWriter, r *http.Request) {
	whID, err := parseUUIDQuery(r, "warehouse_id")
	if err != nil {
		writeError(w, err)
		return
	}
	prodID, err := parseUUIDQuery(r, "product_id")
	if err != nil {
		writeError(w, err)
		return
	}
	refID, err := parseUUIDQuery(r, "reference_id")
	if err != nil {
		writeError(w, err)
		return
	}
	list, err := h.svc.ListStockTransactions(r.Context(), whID, prodID, refID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// --- Media ---

func (h *CatalogHandlers) UploadMedia(w http.ResponseWriter, r *http.Request) {
	emp := getEmployee(r.Context())
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		writeError(w, domain.ErrValidation)
		return
	}

	bucketStr := r.URL.Query().Get("bucket")
	if bucketStr == "" {
		bucketStr = string(domain.MediaBucketRetailPoints)
	}
	var prefix *string
	if p := r.URL.Query().Get("prefix"); p != "" {
		prefix = &p
	}
	filename := header.Filename
	ct := header.Header.Get("Content-Type")

	mf, err := h.svc.UploadMedia(r.Context(), emp.ID, domain.MediaBucket(bucketStr), data, ct, &filename, prefix)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, mf)
}

func (h *CatalogHandlers) GetMediaContent(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "media_id")
	if err != nil {
		writeError(w, err)
		return
	}
	data, ct, err := h.svc.GetMediaContent(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (h *CatalogHandlers) GetMediaThumbnail(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "media_id")
	if err != nil {
		writeError(w, err)
		return
	}
	data, ct, err := h.svc.GetMediaThumbnail(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
