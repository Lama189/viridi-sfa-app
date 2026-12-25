package domain

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type RetailPointShort struct {
	ID            uuid.UUID        `json:"id"`
	Name          string           `json:"name"`
	Address       string           `json:"address"`
	ContactPerson *string          `json:"contact_person,omitempty"`
	PhoneNumber   *string          `json:"phone_number,omitempty"`
	Latitude      *decimal.Decimal `json:"latitude,omitempty"`
	Longitude     *decimal.Decimal `json:"longitude,omitempty"`
}

type WarehouseShort struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type UserShort struct {
	ID       uuid.UUID `json:"id"`
	FullName string    `json:"full_name"`
}

type ProductShort struct {
	ID            uuid.UUID `json:"id"`
	Name          string    `json:"name"`
	Code          *string   `json:"code,omitempty"`
	UnitOfMeasure *string   `json:"unit_of_measure,omitempty"`
}

type OrderItem struct {
	ID           uuid.UUID       `json:"id"`
	OrderID      uuid.UUID       `json:"order_id"`
	ProductID    uuid.UUID       `json:"product_id"`
	Quantity     int             `json:"quantity"`
	PriceAtOrder decimal.Decimal `json:"price_at_order"`
	TotalVolume  decimal.Decimal `json:"total_volume"`
	ProductName  *string         `json:"product_name,omitempty"`
	Product      *ProductShort   `json:"product,omitempty"`
}

func NewOrderItem(orderID, productID uuid.UUID, quantity int, priceAtOrder, totalVolume decimal.Decimal) (*OrderItem, error) {
	if quantity <= 0 {
		return nil, fmt.Errorf("%w: quantity must be positive", ErrValidation)
	}
	if priceAtOrder.IsNegative() {
		return nil, fmt.Errorf("%w: price cannot be negative", ErrValidation)
	}
	if totalVolume.IsNegative() {
		return nil, fmt.Errorf("%w: total volume cannot be negative", ErrValidation)
	}
	return &OrderItem{
		ID:           uuid.New(),
		OrderID:      orderID,
		ProductID:    productID,
		Quantity:     quantity,
		PriceAtOrder: priceAtOrder,
		TotalVolume:  totalVolume,
	}, nil
}

func (i *OrderItem) TotalPrice() decimal.Decimal {
	return i.PriceAtOrder.Mul(decimal.NewFromInt(int64(i.Quantity)))
}

type Order struct {
	ID                  uuid.UUID         `json:"id"`
	WarehouseID         uuid.UUID         `json:"warehouse_id"`
	CreatedByID         uuid.UUID         `json:"created_by_id"`
	RetailPointID       uuid.UUID         `json:"retail_point_id"`
	SourceVisitID       *uuid.UUID        `json:"source_visit_id,omitempty"`
	PlannedVisitID      *uuid.UUID        `json:"planned_visit_id,omitempty"`
	PlannedDeliveryDate *time.Time        `json:"planned_delivery_date,omitempty"`
	DeliveryAgentName   *string           `json:"delivery_agent_name,omitempty"`
	ActualVisitID       *uuid.UUID        `json:"actual_visit_id,omitempty"`
	Status              OrderStatus       `json:"status"`
	PaymentMethod       PaymentMethod     `json:"payment_method"`
	PaymentStatus       PaymentStatus     `json:"payment_status"`
	PaymentProvider     *PaymentProvider  `json:"payment_provider,omitempty"`
	PaymentRef          *string           `json:"payment_ref,omitempty"`
	PaidAt              *time.Time        `json:"paid_at,omitempty"`
	TotalAmount         decimal.Decimal   `json:"total_amount"`
	TotalVolume         decimal.Decimal   `json:"total_volume"`
	CreatedAt           time.Time         `json:"created_at"`
	UpdatedAt           time.Time         `json:"updated_at"`
	Items               []*OrderItem      `json:"items"`
	RetailPoint         *RetailPointShort `json:"retail_point,omitempty"`
	Warehouse           *WarehouseShort   `json:"warehouse,omitempty"`
	CreatedBy           *UserShort        `json:"created_by,omitempty"`
}

func NewOrder(warehouseID, createdByID, retailPointID uuid.UUID, sourceVisitID *uuid.UUID) *Order {
	now := time.Now().UTC()
	return &Order{
		ID:            uuid.New(),
		WarehouseID:   warehouseID,
		CreatedByID:   createdByID,
		RetailPointID: retailPointID,
		SourceVisitID: sourceVisitID,
		Status:        OrderStatusPending,
		PaymentMethod: PaymentMethodCash,
		PaymentStatus: PaymentStatusUnpaid,
		TotalAmount:   decimal.Zero,
		TotalVolume:   decimal.Zero,
		CreatedAt:     now,
		UpdatedAt:     now,
		Items:         make([]*OrderItem, 0),
	}
}

func (o *Order) AddItem(item *OrderItem) error {
	if item.OrderID != o.ID {
		return fmt.Errorf("%w: order item belongs to another order", ErrValidation)
	}
	o.Items = append(o.Items, item)
	o.TotalAmount = o.TotalAmount.Add(item.TotalPrice())
	o.TotalVolume = o.TotalVolume.Add(item.TotalVolume)
	o.touch()
	return nil
}

func (o *Order) RemoveItem(productID uuid.UUID) error {
	for idx, item := range o.Items {
		if item.ProductID == productID {
			o.Items = append(o.Items[:idx], o.Items[idx+1:]...)
			o.TotalAmount = o.TotalAmount.Sub(item.TotalPrice())
			o.TotalVolume = o.TotalVolume.Sub(item.TotalVolume)
			o.touch()
			return nil
		}
	}
	return fmt.Errorf("%w: order item not found", ErrValidation)
}

func (o *Order) ClearItems() {
	o.Items = make([]*OrderItem, 0)
	o.TotalAmount = decimal.Zero
	o.TotalVolume = decimal.Zero
	o.touch()
}

func (o *Order) Confirm(plannedVisitID *uuid.UUID) error {
	if o.Status != OrderStatusPending {
		return fmt.Errorf("%w: only pending orders can be confirmed", ErrInvalidOrderStatus)
	}
	if len(o.Items) == 0 {
		return fmt.Errorf("%w: order must contain at least one item", ErrInvalidOrderState)
	}
	o.Status = OrderStatusConfirmed
	if plannedVisitID != nil {
		o.PlannedVisitID = plannedVisitID
	}
	o.touch()
	return nil
}

func (o *Order) PlanDelivery(plannedVisitID uuid.UUID) error {
	switch o.Status {
	case OrderStatusLoaded, OrderStatusShipped, OrderStatusDelivered, OrderStatusCancelled:
		return fmt.Errorf("%w: cannot plan delivery for order in status '%s'", ErrInvalidOrderStatus, o.Status)
	}
	o.PlannedVisitID = &plannedVisitID
	o.touch()
	return nil
}

func (o *Order) StartAssembly() error {
	if o.Status != OrderStatusPending && o.Status != OrderStatusConfirmed {
		return fmt.Errorf("%w: cannot start assembly for order in status '%s'", ErrInvalidOrderStatus, o.Status)
	}
	if len(o.Items) == 0 {
		return fmt.Errorf("%w: order must contain at least one item", ErrInvalidOrderState)
	}
	o.Status = OrderStatusAssemblyStarted
	o.touch()
	return nil
}

func (o *Order) CompleteAssembly() error {
	if o.Status != OrderStatusAssemblyStarted {
		return fmt.Errorf("%w: cannot complete assembly for order in status '%s'", ErrInvalidOrderStatus, o.Status)
	}
	o.Status = OrderStatusAssembled
	o.touch()
	return nil
}

func (o *Order) Load() error {
	if o.Status != OrderStatusAssembled {
		return fmt.Errorf("%w: cannot load order in status '%s'", ErrInvalidOrderStatus, o.Status)
	}
	o.Status = OrderStatusLoaded
	o.touch()
	return nil
}

func (o *Order) Ship() error {
	switch o.Status {
	case OrderStatusConfirmed, OrderStatusAssemblyStarted, OrderStatusAssembled, OrderStatusLoaded:
		o.Status = OrderStatusShipped
		o.touch()
		return nil
	default:
		return fmt.Errorf("%w: cannot ship order in status '%s'", ErrInvalidOrderStatus, o.Status)
	}
}

func (o *Order) Deliver(actualVisitID *uuid.UUID) error {
	switch o.Status {
	case OrderStatusPending, OrderStatusConfirmed, OrderStatusAssemblyStarted, OrderStatusAssembled, OrderStatusLoaded, OrderStatusShipped:
		if actualVisitID != nil {
			o.ActualVisitID = actualVisitID
		}
		o.Status = OrderStatusDelivered
		o.touch()
		return nil
	default:
		return fmt.Errorf("%w: cannot deliver order in status '%s'", ErrInvalidOrderStatus, o.Status)
	}
}

func (o *Order) Cancel() error {
	if o.Status == OrderStatusDelivered {
		return fmt.Errorf("%w: order in status '%s' cannot be cancelled", ErrInvalidOrderStatus, o.Status)
	}
	if o.Status == OrderStatusCancelled {
		return fmt.Errorf("%w: order is already cancelled", ErrInvalidOrderStatus)
	}
	o.Status = OrderStatusCancelled
	o.touch()
	return nil
}

func (o *Order) Recalculate() {
	totalAmount := decimal.Zero
	totalVolume := decimal.Zero
	for _, item := range o.Items {
		totalAmount = totalAmount.Add(item.TotalPrice())
		totalVolume = totalVolume.Add(item.TotalVolume)
	}
	o.TotalAmount = totalAmount
	o.TotalVolume = totalVolume
	o.touch()
}

func (o *Order) MarkPaid(provider *PaymentProvider, ref *string, now time.Time) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	o.PaymentStatus = PaymentStatusPaid
	o.PaymentProvider = provider
	o.PaymentRef = ref
	o.PaidAt = &now
	o.touch()
}

func (o *Order) MarkRefunded() {
	o.PaymentStatus = PaymentStatusRefunded
	o.touch()
}

func (o *Order) touch() {
	o.UpdatedAt = time.Now().UTC()
}
