package orders

import (
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type OrderItemInput struct {
	ProductID uuid.UUID `json:"product_id"`
	Quantity  int       `json:"quantity"`
}

type CreateOrderDTO struct {
	WarehouseID   uuid.UUID        `json:"warehouse_id"`
	CreatedByID   uuid.UUID        `json:"created_by_id"`
	RetailPointID uuid.UUID        `json:"retail_point_id"`
	SourceVisitID *uuid.UUID       `json:"source_visit_id"`
	Items         []OrderItemInput `json:"items"`
}

type B2CSKUItem struct {
	SKU      string `json:"sku"`
	Quantity int    `json:"quantity"`
}

type B2CProductStock struct {
	SKU               string          `json:"sku"`
	ProductID         uuid.UUID       `json:"product_id"`
	Name              string          `json:"name"`
	Price             decimal.Decimal `json:"price"`
	AvailableQuantity int             `json:"available_quantity"`
}

type B2CStockCheckResult struct {
	WarehouseID uuid.UUID         `json:"warehouse_id"`
	Items       []B2CProductStock `json:"items"`
}

type B2CStockOpResult struct {
	Status      string    `json:"status"`
	Message     string    `json:"message"`
	ReferenceID uuid.UUID `json:"reference_id"`
	WarehouseID uuid.UUID `json:"warehouse_id"`
}
