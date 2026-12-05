package analytics

import (
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Output DTOs

type NotificationOutputDTO struct {
	ID               uuid.UUID      `json:"id"`
	EmployeeID       uuid.UUID      `json:"employee_id"`
	Title            string         `json:"title"`
	Body             string         `json:"body"`
	NotificationType string         `json:"notification_type"`
	Payload          map[string]any `json:"payload"`
	IsRead           bool           `json:"is_read"`
	CreatedAt        time.Time      `json:"created_at"`
	ReadAt           *time.Time     `json:"read_at,omitempty"`
}

type EmployeeDashboardOutputDTO struct {
	TotalPoints          int             `json:"total_points"`
	CompletedPoints      int             `json:"completed_points"`
	RemainingPoints      int             `json:"remaining_points"`
	CompletionPercentage decimal.Decimal `json:"completion_percentage"`
	OrdersCount          int             `json:"orders_count"`
	OrdersAmount         decimal.Decimal `json:"orders_amount"`
	DebtsCount           int             `json:"debts_count"`
}

type ProductReportOutputDTO struct {
	ProductID   uuid.UUID       `json:"product_id"`
	ProductName string          `json:"product_name"`
	QuantityPcs int             `json:"quantity_pcs"`
	VolumeBoxes decimal.Decimal `json:"volume_boxes"`
	TotalAmount decimal.Decimal `json:"total_amount"`
}

type CategoryReportOutputDTO struct {
	CategoryID   uuid.UUID                 `json:"category_id"`
	CategoryName string                    `json:"category_name"`
	QuantityPcs  int                       `json:"quantity_pcs"`
	VolumeBoxes  decimal.Decimal           `json:"volume_boxes"`
	TotalAmount  decimal.Decimal           `json:"total_amount"`
	Products     []*ProductReportOutputDTO `json:"products"`
}

type DailyReportOutputDTO struct {
	TotalAmount      decimal.Decimal            `json:"total_amount"`
	ACBCount         int                        `json:"acb_count"`
	TotalQuantityPcs int                        `json:"total_quantity_pcs"`
	TotalVolumeBoxes decimal.Decimal            `json:"total_volume_boxes"`
	Categories       []*CategoryReportOutputDTO `json:"categories"`
}

// Mappers

func toOutputNotificationDTO(n *domain.Notification) *NotificationOutputDTO {
	if n == nil {
		return nil
	}
	return &NotificationOutputDTO{
		ID:               n.ID,
		EmployeeID:       n.EmployeeID,
		Title:            n.Title,
		Body:             n.Body,
		NotificationType: n.NotificationType,
		Payload:          n.Payload,
		IsRead:           n.IsRead,
		CreatedAt:        n.CreatedAt,
		ReadAt:           n.ReadAt,
	}
}

func toOutputNotificationDTOs(list []*domain.Notification) []*NotificationOutputDTO {
	out := make([]*NotificationOutputDTO, 0, len(list))
	for _, n := range list {
		out = append(out, toOutputNotificationDTO(n))
	}
	return out
}

func toOutputEmployeeDashboardDTO(d *domain.EmployeeDashboard) *EmployeeDashboardOutputDTO {
	if d == nil {
		return nil
	}
	return &EmployeeDashboardOutputDTO{
		TotalPoints:          d.TotalPoints,
		CompletedPoints:      d.CompletedPoints,
		RemainingPoints:      d.RemainingPoints,
		CompletionPercentage: d.CompletionPercentage,
		OrdersCount:          d.OrdersCount,
		OrdersAmount:         d.OrdersAmount,
		DebtsCount:           d.DebtsCount,
	}
}

func toOutputDailyReportDTO(r *domain.DailyReport) *DailyReportOutputDTO {
	if r == nil {
		return nil
	}
	cats := make([]*CategoryReportOutputDTO, 0, len(r.Categories))
	for _, c := range r.Categories {
		prods := make([]*ProductReportOutputDTO, 0, len(c.Products))
		for _, p := range c.Products {
			prods = append(prods, &ProductReportOutputDTO{
				ProductID:   p.ProductID,
				ProductName: p.ProductName,
				QuantityPcs: p.QuantityPcs,
				VolumeBoxes: p.VolumeBoxes,
				TotalAmount: p.TotalAmount,
			})
		}
		cats = append(cats, &CategoryReportOutputDTO{
			CategoryID:   c.CategoryID,
			CategoryName: c.CategoryName,
			QuantityPcs:  c.QuantityPcs,
			VolumeBoxes:  c.VolumeBoxes,
			TotalAmount:  c.TotalAmount,
			Products:     prods,
		})
	}
	return &DailyReportOutputDTO{
		TotalAmount:      r.TotalAmount,
		ACBCount:         r.ACBCount,
		TotalQuantityPcs: r.TotalQuantityPcs,
		TotalVolumeBoxes: r.TotalVolumeBoxes,
		Categories:       cats,
	}
}
