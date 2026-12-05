package domain

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

type Stock struct {
	WarehouseID      uuid.UUID `json:"warehouse_id"`
	ProductID        uuid.UUID `json:"product_id"`
	Quantity         int       `json:"quantity"`
	ReservedQuantity int       `json:"reserved_quantity"`
	UpdatedAt        time.Time `json:"updated_at"`
}

func NewStock(warehouseID, productID uuid.UUID, quantity, reservedQuantity int) (*Stock, error) {
	if quantity < 0 {
		return nil, fmt.Errorf("%w: quantity cannot be negative", ErrValidation)
	}
	if reservedQuantity < 0 {
		return nil, fmt.Errorf("%w: reserved quantity cannot be negative", ErrValidation)
	}
	if reservedQuantity > quantity {
		return nil, fmt.Errorf("%w: reserved quantity cannot exceed quantity", ErrValidation)
	}
	return &Stock{
		WarehouseID:      warehouseID,
		ProductID:        productID,
		Quantity:         quantity,
		ReservedQuantity: reservedQuantity,
		UpdatedAt:        time.Now().UTC(),
	}, nil
}

func (s *Stock) AvailableQuantity() int {
	return s.Quantity - s.ReservedQuantity
}

func (s *Stock) Increase(amount int) error {
	if amount <= 0 {
		return fmt.Errorf("%w: amount must be positive", ErrValidation)
	}
	s.Quantity += amount
	s.touch()
	return nil
}

func (s *Stock) Reserve(amount int) error {
	if amount <= 0 {
		return fmt.Errorf("%w: amount must be positive", ErrValidation)
	}
	if s.AvailableQuantity() < amount {
		return fmt.Errorf("%w: available=%d, required=%d", ErrInsufficientStock, s.AvailableQuantity(), amount)
	}
	s.ReservedQuantity += amount
	s.touch()
	return nil
}

func (s *Stock) ReleaseReservation(amount int) error {
	if amount <= 0 {
		return fmt.Errorf("%w: amount must be positive", ErrValidation)
	}
	if s.ReservedQuantity < amount {
		return fmt.Errorf("%w: reserved=%d, requested_release=%d", ErrInsufficientReservedStock, s.ReservedQuantity, amount)
	}
	s.ReservedQuantity -= amount
	s.touch()
	return nil
}

func (s *Stock) Sell(amount int) error {
	if amount <= 0 {
		return fmt.Errorf("%w: amount must be positive", ErrValidation)
	}
	if s.ReservedQuantity < amount {
		return fmt.Errorf("%w: reserved=%d, required=%d", ErrInsufficientReservation, s.ReservedQuantity, amount)
	}
	s.Quantity -= amount
	s.ReservedQuantity -= amount
	s.touch()
	return nil
}

func (s *Stock) WriteOff(amount int) error {
	if amount <= 0 {
		return fmt.Errorf("%w: amount must be positive", ErrValidation)
	}
	if s.AvailableQuantity() < amount {
		return fmt.Errorf("%w: available=%d, required=%d", ErrInsufficientStock, s.AvailableQuantity(), amount)
	}
	s.Quantity -= amount
	s.touch()
	return nil
}

func (s *Stock) ReturnProduct(amount int) error {
	if amount <= 0 {
		return fmt.Errorf("%w: amount must be positive", ErrValidation)
	}
	s.Quantity += amount
	s.touch()
	return nil
}

func (s *Stock) Adjust(newQuantity int) (int, error) {
	if newQuantity < 0 {
		return 0, fmt.Errorf("%w: quantity cannot be negative", ErrValidation)
	}
	if newQuantity < s.ReservedQuantity {
		return 0, fmt.Errorf("%w: new quantity (%d) cannot be less than reserved quantity (%d)", ErrValidation, newQuantity, s.ReservedQuantity)
	}
	delta := newQuantity - s.Quantity
	s.Quantity = newQuantity
	s.touch()
	return delta, nil
}

func (s *Stock) touch() {
	s.UpdatedAt = time.Now().UTC()
}

type StockTransaction struct {
	ID              uuid.UUID            `json:"id"`
	WarehouseID     uuid.UUID            `json:"warehouse_id"`
	ProductID       uuid.UUID            `json:"product_id"`
	QuantityDelta   int                  `json:"quantity_delta"`
	TransactionType StockTransactionType `json:"transaction_type"`
	ReferenceType   StockReferenceType   `json:"reference_type"`
	ReferenceID     uuid.UUID            `json:"reference_id"`
	ActorType       TransactionActorType `json:"actor_type"`
	CreatedByID     *uuid.UUID           `json:"created_by_id,omitempty"`
	CreatedAt       time.Time            `json:"created_at"`
}

func NewStockTransaction(
	warehouseID, productID uuid.UUID,
	quantityDelta int,
	txType StockTransactionType,
	refType StockReferenceType,
	refID uuid.UUID,
	actorType TransactionActorType,
	createdByID *uuid.UUID,
) *StockTransaction {
	if actorType == "" {
		actorType = ActorSystem
	}
	return &StockTransaction{
		ID:              uuid.New(),
		WarehouseID:     warehouseID,
		ProductID:       productID,
		QuantityDelta:   quantityDelta,
		TransactionType: txType,
		ReferenceType:   refType,
		ReferenceID:     refID,
		ActorType:       actorType,
		CreatedByID:     createdByID,
		CreatedAt:       time.Now().UTC(),
	}
}
