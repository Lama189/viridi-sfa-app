package domain

import (
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Warehouse struct {
	ID       uuid.UUID
	Name     string
	Address  *string
	IsActive bool
}

func NewWarehouse(name string, address *string) *Warehouse {
	return &Warehouse{
		ID:       uuid.New(),
		Name:     name,
		Address:  address,
		IsActive: true,
	}
}

type Category struct {
	ID       uuid.UUID
	Name     string
	IsActive bool
}

func NewCategory(name string) *Category {
	return &Category{
		ID:       uuid.New(),
		Name:     name,
		IsActive: true,
	}
}

type Product struct {
	ID         uuid.UUID
	CategoryID uuid.UUID
	Name       string
	SKU        *string
	PhotoID    *uuid.UUID
	Price      decimal.Decimal
	Volume     decimal.Decimal
	Weight     decimal.Decimal
	ItemsInBox int
	IsActive   bool
}

func NewProduct(
	categoryID uuid.UUID,
	name string,
	price decimal.Decimal,
	sku *string,
	photoID *uuid.UUID,
	volume decimal.Decimal,
	weight decimal.Decimal,
	itemsInBox int,
) *Product {
	if itemsInBox <= 0 {
		itemsInBox = 1
	}
	return &Product{
		ID:         uuid.New(),
		CategoryID: categoryID,
		Name:       name,
		SKU:        sku,
		PhotoID:    photoID,
		Price:      price,
		Volume:     volume,
		Weight:     weight,
		ItemsInBox: itemsInBox,
		IsActive:   true,
	}
}
