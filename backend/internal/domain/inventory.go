package domain

import (
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Warehouse struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Address  *string   `json:"address,omitempty"`
	IsActive bool      `json:"is_active"`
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
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	IsActive bool      `json:"is_active"`
}

func NewCategory(name string) *Category {
	return &Category{
		ID:       uuid.New(),
		Name:     name,
		IsActive: true,
	}
}

type Product struct {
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
