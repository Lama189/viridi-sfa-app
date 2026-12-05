package domain

import (
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type EmployeeDashboard struct {
	TotalPoints          int
	CompletedPoints      int
	RemainingPoints      int
	CompletionPercentage decimal.Decimal
	OrdersCount          int
	OrdersAmount         decimal.Decimal
	DebtsCount           int
}

type ProductReport struct {
	ProductID   uuid.UUID
	ProductName string
	QuantityPcs int
	VolumeBoxes decimal.Decimal
	TotalAmount decimal.Decimal
}

type CategoryReport struct {
	CategoryID   uuid.UUID
	CategoryName string
	QuantityPcs  int
	VolumeBoxes  decimal.Decimal
	TotalAmount  decimal.Decimal
	Products     []*ProductReport
}

type DailyReport struct {
	TotalAmount      decimal.Decimal
	ACBCount         int
	TotalQuantityPcs int
	TotalVolumeBoxes decimal.Decimal
	Categories       []*CategoryReport
}
