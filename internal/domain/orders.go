package domain

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type RetailPointShort struct {
	ID      uuid.UUID
	Name    string
	Address string
}

type WarehouseShort struct {
	ID   uuid.UUID
	Name string
}

type UserShort struct {
	ID       uuid.UUID
	FullName string
}

type ProductShort struct {
	ID            uuid.UUID
	Name          string
	Code          *string
	UnitOfMeasure *string
}

type OrderItem struct {
	ID           uuid.UUID
	OrderID      uuid.UUID
	ProductID    uuid.UUID
	Quantity     int
	PriceAtOrder decimal.Decimal
	TotalVolume  decimal.Decimal
	ProductName  *string
	Product      *ProductShort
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
	ID                  uuid.UUID
	WarehouseID         uuid.UUID
	CreatedByID         uuid.UUID
	RetailPointID       uuid.UUID
	SourceVisitID       *uuid.UUID
	PlannedVisitID      *uuid.UUID
	PlannedDeliveryDate *time.Time
	DeliveryAgentName   *string
	ActualVisitID       *uuid.UUID
	Status              OrderStatus
	TotalAmount         decimal.Decimal
	TotalVolume         decimal.Decimal
	CreatedAt           time.Time
	UpdatedAt           time.Time
	Items               []*OrderItem
	RetailPoint         *RetailPointShort
	Warehouse           *WarehouseShort
	CreatedBy           *UserShort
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

func (o *Order) touch() {
	o.UpdatedAt = time.Now().UTC()
}
