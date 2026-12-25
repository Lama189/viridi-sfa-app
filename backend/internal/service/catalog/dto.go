package catalog

import (
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Input DTOs

type CreateProductDTO struct {
	CategoryID  uuid.UUID       `json:"category_id"`
	Name        string          `json:"name"`
	SKU         *string         `json:"sku"`
	IKPU        *string         `json:"ikpu"`
	PackageCode *string         `json:"package_code"`
	VATPercent  int             `json:"vat_percent"`
	PhotoID     *uuid.UUID      `json:"photo_id"`
	Price       decimal.Decimal `json:"price"`
	Volume      decimal.Decimal `json:"volume"`
	Weight      decimal.Decimal `json:"weight"`
	ItemsInBox  int             `json:"items_in_box"`
}

type UpdateProductDTO struct {
	CategoryID  *uuid.UUID       `json:"category_id"`
	Name        *string          `json:"name"`
	SKU         *string          `json:"sku"`
	IKPU        *string          `json:"ikpu"`
	PackageCode *string          `json:"package_code"`
	VATPercent  *int             `json:"vat_percent"`
	PhotoID     *uuid.UUID       `json:"photo_id"`
	Price       *decimal.Decimal `json:"price"`
	Volume      *decimal.Decimal `json:"volume"`
	Weight      *decimal.Decimal `json:"weight"`
	ItemsInBox  *int             `json:"items_in_box"`
	IsActive    *bool            `json:"is_active"`
}

type StockOperationDTO struct {
	WarehouseID   uuid.UUID                   `json:"warehouse_id"`
	ProductID     uuid.UUID                   `json:"product_id"`
	Quantity      int                         `json:"quantity"`
	ActorType     domain.TransactionActorType `json:"actor_type"`
	ReferenceType domain.StockReferenceType   `json:"reference_type"`
	ReferenceID   *uuid.UUID                  `json:"reference_id"`
	CreatedByID   *uuid.UUID                  `json:"created_by_id"`
}

type StockBatchItemDTO struct {
	ProductID uuid.UUID `json:"product_id"`
	Quantity  int       `json:"quantity"`
}

type StockBatchOperationDTO struct {
	WarehouseID   uuid.UUID                   `json:"warehouse_id"`
	Items         []StockBatchItemDTO         `json:"items"`
	ActorType     domain.TransactionActorType `json:"actor_type"`
	ReferenceType domain.StockReferenceType   `json:"reference_type"`
	ReferenceID   uuid.UUID                   `json:"reference_id"`
	CreatedByID   *uuid.UUID                  `json:"created_by_id"`
}

// Output DTOs

type CategoryOutputDTO struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	IsActive bool      `json:"is_active"`
}

type WarehouseOutputDTO struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Address  *string   `json:"address,omitempty"`
	IsActive bool      `json:"is_active"`
}

type ProductOutputDTO struct {
	ID          uuid.UUID       `json:"id"`
	CategoryID  uuid.UUID       `json:"category_id"`
	Name        string          `json:"name"`
	SKU         *string         `json:"sku,omitempty"`
	IKPU        *string         `json:"ikpu,omitempty"`
	PackageCode *string         `json:"package_code,omitempty"`
	VATPercent  int             `json:"vat_percent"`
	PhotoID     *uuid.UUID      `json:"photo_id,omitempty"`
	Price       decimal.Decimal `json:"price"`
	Volume      decimal.Decimal `json:"volume"`
	Weight      decimal.Decimal `json:"weight"`
	ItemsInBox  int             `json:"items_in_box"`
	IsActive    bool            `json:"is_active"`
}

type StockOutputDTO struct {
	WarehouseID       uuid.UUID `json:"warehouse_id"`
	ProductID         uuid.UUID `json:"product_id"`
	Quantity          int       `json:"quantity"`
	ReservedQuantity  int       `json:"reserved_quantity"`
	AvailableQuantity int       `json:"available_quantity"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type StockTransactionOutputDTO struct {
	ID              uuid.UUID                   `json:"id"`
	WarehouseID     uuid.UUID                   `json:"warehouse_id"`
	ProductID       uuid.UUID                   `json:"product_id"`
	QuantityDelta   int                         `json:"quantity_delta"`
	TransactionType domain.StockTransactionType `json:"transaction_type"`
	ReferenceType   domain.StockReferenceType   `json:"reference_type"`
	ReferenceID     uuid.UUID                   `json:"reference_id"`
	ActorType       domain.TransactionActorType `json:"actor_type"`
	CreatedByID     *uuid.UUID                  `json:"created_by_id,omitempty"`
	CreatedAt       time.Time                   `json:"created_at"`
}

type MediaFileOutputDTO struct {
	ID                  uuid.UUID `json:"id"`
	Bucket              string    `json:"bucket"`
	OriginalObjectName  string    `json:"original_object_name"`
	ThumbnailObjectName *string   `json:"thumbnail_object_name,omitempty"`
	ContentType         string    `json:"content_type"`
	Size                int64     `json:"size"`
	OriginalFilename    *string   `json:"original_filename,omitempty"`
	UploadedBy          uuid.UUID `json:"uploaded_by"`
	CreatedAt           time.Time `json:"created_at"`
}

type WarehouseShortOutputDTO struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type StockSummaryOutputDTO struct {
	Warehouse         *WarehouseShortOutputDTO `json:"warehouse"`
	Quantity          int                      `json:"quantity"`
	ReservedQuantity  int                      `json:"reserved_quantity"`
	AvailableQuantity int                      `json:"available_quantity"`
}

type ProductWithStockOutputDTO struct {
	ID         uuid.UUID              `json:"id"`
	Name       string                 `json:"name"`
	SKU        *string                `json:"sku,omitempty"`
	Price      decimal.Decimal        `json:"price"`
	Volume     decimal.Decimal        `json:"volume"`
	Weight     decimal.Decimal        `json:"weight"`
	ItemsInBox int                    `json:"items_in_box"`
	Category   *CategoryOutputDTO     `json:"category"`
	PhotoID    *uuid.UUID             `json:"photo_id,omitempty"`
	Stock      *StockSummaryOutputDTO `json:"stock,omitempty"`
}

// Mappers

func toOutputCategoryDTO(c *domain.Category) *CategoryOutputDTO {
	if c == nil {
		return nil
	}
	return &CategoryOutputDTO{ID: c.ID, Name: c.Name, IsActive: c.IsActive}
}

func toOutputCategoryDTOs(list []*domain.Category) []*CategoryOutputDTO {
	out := make([]*CategoryOutputDTO, 0, len(list))
	for _, c := range list {
		out = append(out, toOutputCategoryDTO(c))
	}
	return out
}

func toOutputWarehouseDTO(w *domain.Warehouse) *WarehouseOutputDTO {
	if w == nil {
		return nil
	}
	return &WarehouseOutputDTO{ID: w.ID, Name: w.Name, Address: w.Address, IsActive: w.IsActive}
}

func toOutputWarehouseDTOs(list []*domain.Warehouse) []*WarehouseOutputDTO {
	out := make([]*WarehouseOutputDTO, 0, len(list))
	for _, w := range list {
		out = append(out, toOutputWarehouseDTO(w))
	}
	return out
}

func toOutputProductDTO(p *domain.Product) *ProductOutputDTO {
	if p == nil {
		return nil
	}
	return &ProductOutputDTO{
		ID:          p.ID,
		CategoryID:  p.CategoryID,
		Name:        p.Name,
		SKU:         p.SKU,
		IKPU:        p.IKPU,
		PackageCode: p.PackageCode,
		VATPercent:  p.VATPercent,
		PhotoID:     p.PhotoID,
		Price:       p.Price,
		Volume:      p.Volume,
		Weight:      p.Weight,
		ItemsInBox:  p.ItemsInBox,
		IsActive:    p.IsActive,
	}
}

func toOutputProductDTOs(list []*domain.Product) []*ProductOutputDTO {
	out := make([]*ProductOutputDTO, 0, len(list))
	for _, p := range list {
		out = append(out, toOutputProductDTO(p))
	}
	return out
}

func toOutputStockDTO(st *domain.Stock) *StockOutputDTO {
	if st == nil {
		return nil
	}
	return &StockOutputDTO{
		WarehouseID:       st.WarehouseID,
		ProductID:         st.ProductID,
		Quantity:          st.Quantity,
		ReservedQuantity:  st.ReservedQuantity,
		AvailableQuantity: st.AvailableQuantity(),
		UpdatedAt:         st.UpdatedAt,
	}
}

func toOutputStockTransactionDTO(tx *domain.StockTransaction) *StockTransactionOutputDTO {
	if tx == nil {
		return nil
	}
	return &StockTransactionOutputDTO{
		ID:              tx.ID,
		WarehouseID:     tx.WarehouseID,
		ProductID:       tx.ProductID,
		QuantityDelta:   tx.QuantityDelta,
		TransactionType: tx.TransactionType,
		ReferenceType:   tx.ReferenceType,
		ReferenceID:     tx.ReferenceID,
		ActorType:       tx.ActorType,
		CreatedByID:     tx.CreatedByID,
		CreatedAt:       tx.CreatedAt,
	}
}

func toOutputStockTransactionDTOs(list []*domain.StockTransaction) []*StockTransactionOutputDTO {
	out := make([]*StockTransactionOutputDTO, 0, len(list))
	for _, tx := range list {
		out = append(out, toOutputStockTransactionDTO(tx))
	}
	return out
}

func toOutputMediaFileDTO(m *domain.MediaFile) *MediaFileOutputDTO {
	if m == nil {
		return nil
	}
	return &MediaFileOutputDTO{
		ID:                  m.ID,
		Bucket:              m.Bucket,
		OriginalObjectName:  m.OriginalObjectName,
		ThumbnailObjectName: m.ThumbnailObjectName,
		ContentType:         m.ContentType,
		Size:                m.Size,
		OriginalFilename:    m.OriginalFilename,
		UploadedBy:          m.UploadedBy,
		CreatedAt:           m.CreatedAt,
	}
}

func toOutputProductWithStockDTOs(list []*uow.ProductWithStock) []*ProductWithStockOutputDTO {
	out := make([]*ProductWithStockOutputDTO, 0, len(list))
	for _, p := range list {
		var stockOut *StockSummaryOutputDTO
		if p.Stock != nil {
			var whOut *WarehouseShortOutputDTO
			if p.Stock.Warehouse != nil {
				whOut = &WarehouseShortOutputDTO{ID: p.Stock.Warehouse.ID, Name: p.Stock.Warehouse.Name}
			}
			stockOut = &StockSummaryOutputDTO{
				Warehouse:         whOut,
				Quantity:          p.Stock.Quantity,
				ReservedQuantity:  p.Stock.ReservedQuantity,
				AvailableQuantity: p.Stock.AvailableQuantity,
			}
		}
		out = append(out, &ProductWithStockOutputDTO{
			ID:         p.ID,
			Name:       p.Name,
			SKU:        p.SKU,
			Price:      p.Price,
			Volume:     p.Volume,
			Weight:     p.Weight,
			ItemsInBox: p.ItemsInBox,
			Category:   toOutputCategoryDTO(p.Category),
			PhotoID:    p.PhotoID,
			Stock:      stockOut,
		})
	}
	return out
}
