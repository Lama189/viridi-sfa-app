package catalog

import (
	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type CreateProductDTO struct {
	CategoryID uuid.UUID
	Name       string
	SKU        *string
	PhotoID    *uuid.UUID
	Price      decimal.Decimal
	Volume     decimal.Decimal
	Weight     decimal.Decimal
	ItemsInBox int
}

type UpdateProductDTO struct {
	CategoryID *uuid.UUID
	Name       *string
	SKU        *string
	PhotoID    *uuid.UUID
	Price      *decimal.Decimal
	Volume     *decimal.Decimal
	Weight     *decimal.Decimal
	ItemsInBox *int
	IsActive   *bool
}

type StockOperationDTO struct {
	WarehouseID   uuid.UUID
	ProductID     uuid.UUID
	Quantity      int
	ActorType     domain.TransactionActorType
	ReferenceType domain.StockReferenceType
	ReferenceID   *uuid.UUID
	CreatedByID   *uuid.UUID
}

type StockBatchItemDTO struct {
	ProductID uuid.UUID
	Quantity  int
}

type StockBatchOperationDTO struct {
	WarehouseID   uuid.UUID
	Items         []StockBatchItemDTO
	ActorType     domain.TransactionActorType
	ReferenceType domain.StockReferenceType
	ReferenceID   uuid.UUID
	CreatedByID   *uuid.UUID
}
