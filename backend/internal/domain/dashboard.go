package domain

import (
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type EmployeeDashboard struct {
	TotalPoints          int             `json:"total_points"`
	CompletedPoints      int             `json:"completed_points"`
	RemainingPoints      int             `json:"remaining_points"`
	CompletionPercentage decimal.Decimal `json:"completion_percentage"`
	OrdersCount          int             `json:"orders_count"`
	OrdersAmount         decimal.Decimal `json:"orders_amount"`
	DebtsCount           int             `json:"debts_count"`
}

type ProductReport struct {
	ProductID   uuid.UUID       `json:"product_id"`
	ProductName string          `json:"product_name"`
	QuantityPcs int             `json:"quantity_pcs"`
	VolumeBoxes decimal.Decimal `json:"volume_boxes"`
	TotalAmount decimal.Decimal `json:"total_amount"`
}

type CategoryReport struct {
	CategoryID   uuid.UUID        `json:"category_id"`
	CategoryName string           `json:"category_name"`
	QuantityPcs  int              `json:"quantity_pcs"`
	VolumeBoxes  decimal.Decimal  `json:"volume_boxes"`
	TotalAmount  decimal.Decimal  `json:"total_amount"`
	Products     []*ProductReport `json:"products"`
}

type DailyReport struct {
	TotalAmount      decimal.Decimal   `json:"total_amount"`
	ACBCount         int               `json:"acb_count"`
	TotalQuantityPcs int               `json:"total_quantity_pcs"`
	TotalVolumeBoxes decimal.Decimal   `json:"total_volume_boxes"`
	Categories       []*CategoryReport `json:"categories"`
}
