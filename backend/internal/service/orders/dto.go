package orders

import (
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Input DTOs

type OrderItemInput struct {
	ProductID uuid.UUID `json:"product_id"`
	Quantity  int       `json:"quantity"`
}

type CreateOrderDTO struct {
	WarehouseID   uuid.UUID             `json:"warehouse_id"`
	CreatedByID   uuid.UUID             `json:"created_by_id"`
	RetailPointID uuid.UUID             `json:"retail_point_id"`
	SourceVisitID *uuid.UUID            `json:"source_visit_id"`
	PaymentMethod *domain.PaymentMethod `json:"payment_method"`
	Items         []OrderItemInput      `json:"items"`
}

type B2CSKUItem struct {
	SKU      string `json:"sku"`
	Quantity int    `json:"quantity"`
}

// Output DTOs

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

type OrderRetailPointShortDTO struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Address string    `json:"address"`
}

type OrderWarehouseShortDTO struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type OrderUserShortDTO struct {
	ID       uuid.UUID `json:"id"`
	FullName string    `json:"full_name"`
}

type OrderProductShortDTO struct {
	ID            uuid.UUID `json:"id"`
	Name          string    `json:"name"`
	Code          *string   `json:"code,omitempty"`
	UnitOfMeasure *string   `json:"unit_of_measure,omitempty"`
}

type OrderItemOutputDTO struct {
	ID           uuid.UUID             `json:"id"`
	OrderID      uuid.UUID             `json:"order_id"`
	ProductID    uuid.UUID             `json:"product_id"`
	Quantity     int                   `json:"quantity"`
	PriceAtOrder decimal.Decimal       `json:"price_at_order"`
	TotalVolume  decimal.Decimal       `json:"total_volume"`
	ProductName  *string               `json:"product_name,omitempty"`
	Product      *OrderProductShortDTO `json:"product,omitempty"`
}

type OrderOutputDTO struct {
	ID                  uuid.UUID                 `json:"id"`
	WarehouseID         uuid.UUID                 `json:"warehouse_id"`
	CreatedByID         uuid.UUID                 `json:"created_by_id"`
	RetailPointID       uuid.UUID                 `json:"retail_point_id"`
	SourceVisitID       *uuid.UUID                `json:"source_visit_id,omitempty"`
	PlannedVisitID      *uuid.UUID                `json:"planned_visit_id,omitempty"`
	PlannedDeliveryDate *time.Time                `json:"planned_delivery_date,omitempty"`
	DeliveryAgentName   *string                   `json:"delivery_agent_name,omitempty"`
	ActualVisitID       *uuid.UUID                `json:"actual_visit_id,omitempty"`
	Status              domain.OrderStatus        `json:"status"`
	PaymentMethod       domain.PaymentMethod      `json:"payment_method"`
	PaymentStatus       domain.PaymentStatus      `json:"payment_status"`
	PaymentProvider     *domain.PaymentProvider   `json:"payment_provider,omitempty"`
	PaymentRef          *string                   `json:"payment_ref,omitempty"`
	PaidAt              *time.Time                `json:"paid_at,omitempty"`
	TotalAmount         decimal.Decimal           `json:"total_amount"`
	TotalVolume         decimal.Decimal           `json:"total_volume"`
	CreatedAt           time.Time                 `json:"created_at"`
	UpdatedAt           time.Time                 `json:"updated_at"`
	Items               []*OrderItemOutputDTO     `json:"items"`
	RetailPoint         *OrderRetailPointShortDTO `json:"retail_point,omitempty"`
	Warehouse           *OrderWarehouseShortDTO   `json:"warehouse,omitempty"`
	CreatedBy           *OrderUserShortDTO        `json:"created_by,omitempty"`
}

// Mappers

func toOutputOrderItemDTO(it *domain.OrderItem) *OrderItemOutputDTO {
	if it == nil {
		return nil
	}
	var prod *OrderProductShortDTO
	if it.Product != nil {
		prod = &OrderProductShortDTO{
			ID:            it.Product.ID,
			Name:          it.Product.Name,
			Code:          it.Product.Code,
			UnitOfMeasure: it.Product.UnitOfMeasure,
		}
	}
	return &OrderItemOutputDTO{
		ID:           it.ID,
		OrderID:      it.OrderID,
		ProductID:    it.ProductID,
		Quantity:     it.Quantity,
		PriceAtOrder: it.PriceAtOrder,
		TotalVolume:  it.TotalVolume,
		ProductName:  it.ProductName,
		Product:      prod,
	}
}

func toOutputOrderDTO(o *domain.Order) *OrderOutputDTO {
	if o == nil {
		return nil
	}
	items := make([]*OrderItemOutputDTO, 0, len(o.Items))
	for _, it := range o.Items {
		items = append(items, toOutputOrderItemDTO(it))
	}
	var rp *OrderRetailPointShortDTO
	if o.RetailPoint != nil {
		rp = &OrderRetailPointShortDTO{
			ID:      o.RetailPoint.ID,
			Name:    o.RetailPoint.Name,
			Address: o.RetailPoint.Address,
		}
	}
	var wh *OrderWarehouseShortDTO
	if o.Warehouse != nil {
		wh = &OrderWarehouseShortDTO{ID: o.Warehouse.ID, Name: o.Warehouse.Name}
	}
	var cb *OrderUserShortDTO
	if o.CreatedBy != nil {
		cb = &OrderUserShortDTO{ID: o.CreatedBy.ID, FullName: o.CreatedBy.FullName}
	}
	return &OrderOutputDTO{
		ID:                  o.ID,
		WarehouseID:         o.WarehouseID,
		CreatedByID:         o.CreatedByID,
		RetailPointID:       o.RetailPointID,
		SourceVisitID:       o.SourceVisitID,
		PlannedVisitID:      o.PlannedVisitID,
		PlannedDeliveryDate: o.PlannedDeliveryDate,
		DeliveryAgentName:   o.DeliveryAgentName,
		ActualVisitID:       o.ActualVisitID,
		Status:              o.Status,
		PaymentMethod:       o.PaymentMethod,
		PaymentStatus:       o.PaymentStatus,
		PaymentProvider:     o.PaymentProvider,
		PaymentRef:          o.PaymentRef,
		PaidAt:              o.PaidAt,
		TotalAmount:         o.TotalAmount,
		TotalVolume:         o.TotalVolume,
		CreatedAt:           o.CreatedAt,
		UpdatedAt:           o.UpdatedAt,
		Items:               items,
		RetailPoint:         rp,
		Warehouse:           wh,
		CreatedBy:           cb,
	}
}

func toOutputOrderDTOs(list []*domain.Order) []*OrderOutputDTO {
	out := make([]*OrderOutputDTO, 0, len(list))
	for _, o := range list {
		out = append(out, toOutputOrderDTO(o))
	}
	return out
}
