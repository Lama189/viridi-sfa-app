package catalog

import (
	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type CreateProductDTO struct {
	CategoryID uuid.UUID       `json:"category_id"`
	Name       string          `json:"name"`
	SKU        *string         `json:"sku"`
	PhotoID    *uuid.UUID      `json:"photo_id"`
	Price      decimal.Decimal `json:"price"`
	Volume     decimal.Decimal `json:"volume"`
	Weight     decimal.Decimal `json:"weight"`
	ItemsInBox int             `json:"items_in_box"`
}

type UpdateProductDTO struct {
	CategoryID *uuid.UUID       `json:"category_id"`
	Name       *string          `json:"name"`
	SKU        *string          `json:"sku"`
	PhotoID    *uuid.UUID       `json:"photo_id"`
	Price      *decimal.Decimal `json:"price"`
	Volume     *decimal.Decimal `json:"volume"`
	Weight     *decimal.Decimal `json:"weight"`
	ItemsInBox *int             `json:"items_in_box"`
	IsActive   *bool            `json:"is_active"`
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
